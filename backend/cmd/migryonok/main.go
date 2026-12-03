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

	"github.com/arrrrtur/migryonok/backend/internal/bot"
	"github.com/arrrrtur/migryonok/backend/internal/config"
	"github.com/arrrrtur/migryonok/backend/internal/httpapi"
	"github.com/arrrrtur/migryonok/backend/internal/reminders"
	"github.com/arrrrtur/migryonok/backend/internal/storage"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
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
		InitDataTTL: cfg.InitDataTTL,
		CORSOrigins: cfg.CORSOrigins,
		Reports:     b,
		PublicURL:   cfg.WebAppURL,
	}
	if cfg.BotWebhookURL != "" {
		api.BotWebhook = b.API().WebhookHandler()
	}

	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: api.Router(), ReadHeaderTimeout: 10 * time.Second}

	g, ctx := errgroup.WithContext(ctx)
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

	return g.Wait()
}
