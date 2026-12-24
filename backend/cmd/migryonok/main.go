// Команда migryonok запускает в одном процессе REST API для Mini App,
// Telegram-бота и планировщик напоминаний.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/arrrrtur/migryonok/backend/internal/alert"
	"github.com/arrrrtur/migryonok/backend/internal/bot"
	"github.com/arrrrtur/migryonok/backend/internal/config"
	"github.com/arrrrtur/migryonok/backend/internal/httpapi"
	"github.com/arrrrtur/migryonok/backend/internal/reminders"
	"github.com/arrrrtur/migryonok/backend/internal/storage"
)

func main() {
	alerts := alert.New(time.Now)
	log := slog.New(alerts.Handler(slog.NewJSONHandler(os.Stdout, nil)))
	slog.SetDefault(log)

	if err := run(log, alerts); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger, alerts *alert.Notifier) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := storage.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := storage.Migrate(ctx, pool); err != nil {
		return err
	}

	b, err := bot.New(bot.Options{
		Token:         cfg.BotToken,
		WebAppURL:     cfg.WebAppURL,
		WebhookSecret: cfg.BotWebhookSecret,
		Pool:          pool,
		Log:           log,
	})
	if err != nil {
		return err
	}

	api := &httpapi.Server{
		Pool:        pool,
		Log:         log,
		BotToken:    cfg.BotToken,
		LinkSecret:  cfg.LinkSecret,
		InitDataTTL: cfg.InitDataTTL,
		CORSOrigins: cfg.CORSOrigins,
		Reports:     b,
		PublicURL:   cfg.WebAppURL,
		Alert:       alerts.Report,
	}
	if cfg.BotWebhookURL != "" {
		api.BotWebhook = b.API().WebhookHandler()
	}

	srv := &http.Server{
		Addr: cfg.HTTPAddr, Handler: api.Router(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		// Больше предела на запрос в httpapi: сначала срабатывает он, и клиент получает ответ.
		WriteTimeout:   60 * time.Second,
		IdleTimeout:    2 * time.Minute,
		MaxHeaderBytes: 32 << 10,
	}

	// Сообщения владельцу; без ALERT_CHAT_ID сбои видны только в журнале.
	notify := func(ctx context.Context, text string) error {
		if cfg.AlertChatID == 0 {
			return nil
		}

		return b.SendAlert(ctx, cfg.AlertChatID, text)
	}

	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		alerts.Run(ctx, notify, log)
		return nil
	})
	g.Go(func() error {
		log.Info("http listening", "addr", cfg.HTTPAddr)

		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}

		return nil
	})
	g.Go(func() error {
		<-ctx.Done()

		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()

		return srv.Shutdown(shutdownCtx)
	})
	g.Go(func() error {
		b.Setup(ctx)
		// Сообщение о запуске приходит и после падения: контейнер поднимается сам, и без него сбой не виден.
		if err := notify(ctx, "Мигрёнок запущен, версия "+cfg.Version); err != nil {
			log.Warn("alert not sent", "err", err)
		}

		if cfg.BotWebhookURL != "" {
			// Адрес webhook регистрируется один раз через setWebhook (см. README).
			b.API().StartWebhook(ctx)
		} else {
			b.API().Start(ctx) // long polling, удобно локально
		}

		return nil
	})
	g.Go(func() error {
		w := &reminders.Worker{Pool: pool, Sender: b, Log: log}
		return w.Run(ctx)
	})

	// Остановка по сигналу (обновление) заканчивается отменой контекста, остальное — падение.
	if err = g.Wait(); err != nil && !errors.Is(err, context.Canceled) {
		last, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()

		if sendErr := notify(last, "⚠️ Сбой: Мигрёнок остановился, причина в журнале сервера"); sendErr != nil {
			log.Warn("alert not sent", "err", sendErr)
		}
	}

	return err
}
