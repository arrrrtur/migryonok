// Package bot — Telegram-бот @migryonok_bot: /start с кнопкой Mini App,
// отправка напоминаний и ответы на inline-кнопки чек-ина.
package bot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/arrrrtur/migryonok/backend/internal/reminders"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

const (
	checkinPrefix = "checkin:"
	deletePrefix  = "delete:"
)

type Bot struct {
	api       *tgbot.Bot
	pool      *pgxpool.Pool
	webAppURL string
	log       *slog.Logger
}

type Options struct {
	Token         string
	WebAppURL     string
	WebhookSecret string
	Pool          *pgxpool.Pool
	Log           *slog.Logger
}

func New(o Options) (*Bot, error) {
	b := &Bot{webAppURL: o.WebAppURL, pool: o.Pool, log: o.Log}

	opts := []tgbot.Option{
		tgbot.WithDefaultHandler(b.onDefault),
		tgbot.WithCallbackQueryDataHandler(checkinPrefix, tgbot.MatchTypePrefix, b.onCheckin),
		tgbot.WithCallbackQueryDataHandler(deletePrefix, tgbot.MatchTypePrefix, b.onDeleteConfirm),
		tgbot.WithCallbackQueryDataHandler(attackEndPrefix, tgbot.MatchTypePrefix, b.onAttackEnd),
	}
	if o.WebhookSecret != "" {
		opts = append(opts, tgbot.WithWebhookSecretToken(o.WebhookSecret))
	}

	api, err := tgbot.New(o.Token, opts...)
	if err != nil {
		return nil, fmt.Errorf("bot: %w", err)
	}

	api.RegisterHandler(tgbot.HandlerTypeMessageText, "/start", tgbot.MatchTypePrefix, b.onStart)
	api.RegisterHandler(tgbot.HandlerTypeMessageText, "/delete", tgbot.MatchTypeExact, b.onDelete)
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
			"Записать приступ можно за три тапа, а вечером я спрошу, как прошёл день. " +
			"Я не ставлю диагнозов и не заменяю врача.",
		ReplyMarkup: b.openAppMarkup("Открыть дневник"),
	})
	if err != nil {
		b.log.Warn("start reply", "err", err)
	}
}

func (b *Bot) onDefault(ctx context.Context, api *tgbot.Bot, u *models.Update) {
	if u.Message == nil {
		return
	}

	_, _ = api.SendMessage(ctx, &tgbot.SendMessageParams{
		ChatID:      u.Message.Chat.ID,
		Text:        "Дневник открывается кнопкой ниже.",
		ReplyMarkup: b.openAppMarkup("Открыть дневник"),
	})
}

// onCheckin обрабатывает ответ на вечерний чек-ин «Голова сегодня болела?».
// TODO(spec reminders): записать day_logs по local_date пользователя.
func (b *Bot) onCheckin(ctx context.Context, api *tgbot.Bot, u *models.Update) {
	cq := u.CallbackQuery
	answer := strings.TrimPrefix(cq.Data, checkinPrefix)

	reply := map[string]string{
		"none":   "Отлично, отметил спокойный день 🌿",
		"mild":   "Записал. Если захочется, добавь детали в дневнике.",
		"strong": "Сочувствую. Запиши детали, когда станет легче.",
	}[answer]
	if reply == "" {
		reply = "Записал."
	}

	_, _ = api.AnswerCallbackQuery(ctx, &tgbot.AnswerCallbackQueryParams{CallbackQueryID: cq.ID, Text: reply})
}

// SendReminder реализует reminders.Sender.
func (b *Bot) SendReminder(ctx context.Context, r db.Reminder) error {
	p := &tgbot.SendMessageParams{ChatID: r.UserID}
	switch r.Kind {
	case "daily_checkin":
		p.Text = "Как голова сегодня?"
		p.ReplyMarkup = &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{{
			{Text: "Не болела", CallbackData: checkinPrefix + "none"},
			{Text: "Слегка", CallbackData: checkinPrefix + "mild"},
			{Text: "Сильно", CallbackData: checkinPrefix + "strong"},
		}}}
	case "preventive_med":
		p.Text = "Время профилактической таблетки 💊"
	case "rest_check":
		if err := b.restCheck(ctx, r, p); err != nil {
			if errors.Is(err, errSkip) {
				return nil
			}

			return err
		}
	case "med_followup":
		p.Text = "Прошло два часа. Таблетка помогла?"
		// TODO(spec medications): кнопки «нет / частично / полностью» → med_intakes.relief.
	default:
		p.Text = "Напоминание от Мигрёнка"
	}

	_, err := b.api.SendMessage(ctx, p)
	if errors.Is(err, tgbot.ErrorForbidden) {
		return reminders.ErrRecipientBlocked
	}

	return err
}
