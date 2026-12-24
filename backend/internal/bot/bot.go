// Package bot — Telegram-бот @migryonok_bot: /start с кнопкой Mini App,
// отправка напоминаний и ответы на inline-кнопки чек-ина.
package bot

import (
	"context"
	"fmt"
	"log/slog"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	checkinPrefix    = "checkin:"
	reliefPrefix     = "relief:"
	preventivePrefix = "took:"
	deletePrefix     = "delete:"
	dosePrefix       = "dose:"
	missedPrefix     = "missed:"
	factorPrefix     = "factor:"
)

type Bot struct {
	api       *tgbot.Bot
	pool      *pgxpool.Pool
	webAppURL string
	log       *slog.Logger
	stickers  stickerCache
}

type Options struct {
	Token         string
	WebAppURL     string
	WebhookSecret string
	Pool          *pgxpool.Pool
	Log           *slog.Logger

	telegram []tgbot.Option // тесты подменяют сервер Bot API
}

func New(o Options) (*Bot, error) {
	b := &Bot{webAppURL: o.WebAppURL, pool: o.Pool, log: o.Log}

	opts := []tgbot.Option{
		tgbot.WithDefaultHandler(b.onDefault),
		tgbot.WithMiddlewares(b.trackBlock),
		tgbot.WithCallbackQueryDataHandler(checkinPrefix, tgbot.MatchTypePrefix, b.onCheckin),
		tgbot.WithCallbackQueryDataHandler(deletePrefix, tgbot.MatchTypePrefix, b.onDeleteConfirm),
		tgbot.WithCallbackQueryDataHandler(attackEndPrefix, tgbot.MatchTypePrefix, b.onOldCard),
		tgbot.WithCallbackQueryDataHandler(reliefPrefix, tgbot.MatchTypePrefix, b.onRelief),
		tgbot.WithCallbackQueryDataHandler(preventivePrefix, tgbot.MatchTypePrefix, b.onPreventiveTaken),
		tgbot.WithCallbackQueryDataHandler(dosePrefix, tgbot.MatchTypePrefix, b.onDose),
		tgbot.WithCallbackQueryDataHandler(missedPrefix, tgbot.MatchTypePrefix, b.onMissed),
		tgbot.WithCallbackQueryDataHandler(factorPrefix, tgbot.MatchTypePrefix, b.onFactor),
		tgbot.WithCallbackQueryDataHandler(painPrefix, tgbot.MatchTypePrefix, b.onPain),
		tgbot.WithCallbackQueryDataHandler(painMedPrefix, tgbot.MatchTypePrefix, b.onOldCard),
		tgbot.WithCallbackQueryDataHandler(checkPrefix, tgbot.MatchTypePrefix, b.onOldCard),
		tgbot.WithCallbackQueryDataHandler(cardPrefix, tgbot.MatchTypePrefix, b.onCard),
		tgbot.WithCallbackQueryDataHandler(habitPrefix, tgbot.MatchTypePrefix, b.onHabit),
	}
	if o.WebhookSecret != "" {
		opts = append(opts, tgbot.WithWebhookSecretToken(o.WebhookSecret))
	}

	api, err := tgbot.New(o.Token, append(opts, o.telegram...)...)
	if err != nil {
		return nil, fmt.Errorf("bot: %w", err)
	}

	api.RegisterHandler(tgbot.HandlerTypeMessageText, "/start", tgbot.MatchTypePrefix, b.onStart)
	api.RegisterHandler(tgbot.HandlerTypeMessageText, "/delete", tgbot.MatchTypeExact, b.onDelete)
	api.RegisterHandler(tgbot.HandlerTypeMessageText, "/today", tgbot.MatchTypeExact, b.onToday)
	b.api = api

	return b, nil
}

// API отдаёт клиент Bot API (Start, StartWebhook, WebhookHandler).
func (b *Bot) API() *tgbot.Bot { return b.api }

func (b *Bot) openAppMarkup(text string) models.ReplyMarkup {
	if b.webAppURL == "" {
		return nil
	}

	return &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{{
		{Text: text, WebApp: &models.WebAppInfo{URL: b.webAppURL}},
	}}}
}

func (b *Bot) onStart(ctx context.Context, api *tgbot.Bot, u *models.Update) {
	_, err := api.SendMessage(ctx, &tgbot.SendMessageParams{
		ChatID: u.Message.Chat.ID,
		Text: "Привет! Я Мигрёнок, дневник головной боли.\n\n" +
			"Дневник можно вести прямо здесь. Если болит, нажмите «🤕 Болит» внизу. Сегодняшний день можно отметить командой /today. " +
			"Весь дневник открывается кнопкой «Дневник» слева от поля ввода, а вечером я спрошу, " +
			"как прошёл день. Я не ставлю диагнозов и не заменяю врача.",
		ReplyMarkup: painKeyboard(),
	})
	if err != nil {
		b.log.Warn("start reply", "err", err)
	}
}

func (b *Bot) onDefault(ctx context.Context, api *tgbot.Bot, u *models.Update) {
	if u.Message == nil || u.Message.From == nil {
		return
	}

	if isPainText(u.Message.Text) {
		b.onPainText(ctx, u.Message)
		return
	}

	_, _ = api.SendMessage(ctx, &tgbot.SendMessageParams{
		ChatID:      u.Message.Chat.ID,
		Text:        "Если болит, нажмите «🤕 Болит» внизу. Дневник открывается кнопкой «Дневник» слева от поля ввода.",
		ReplyMarkup: painKeyboard(),
	})
}

// Setup настраивает кнопку меню (открывает Mini App) и список команд. Ошибки не фатальны.
func (b *Bot) Setup(ctx context.Context) {
	if b.webAppURL != "" {
		_, err := b.api.SetChatMenuButton(ctx, &tgbot.SetChatMenuButtonParams{
			MenuButton: models.MenuButtonWebApp{Type: models.MenuButtonTypeWebApp, Text: "Дневник", WebApp: models.WebAppInfo{URL: b.webAppURL}},
		})
		if err != nil {
			b.log.Warn("set menu button", "err", err)
		}
	}

	_, err := b.api.SetMyCommands(ctx, &tgbot.SetMyCommandsParams{Commands: []models.BotCommand{
		{Command: "start", Description: "Открыть дневник"},
		{Command: "today", Description: "Отметить сегодняшний день"},
		{Command: "delete", Description: "Удалить все мои данные"},
	}})
	if err != nil {
		b.log.Warn("set commands", "err", err)
	}
}
