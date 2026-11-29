package bot

import (
	"context"
	"strconv"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// onDelete спрашивает подтверждение удаления всех данных (152-ФЗ / GDPR).
func (b *Bot) onDelete(ctx context.Context, api *tgbot.Bot, u *models.Update) {
	_, err := api.SendMessage(ctx, &tgbot.SendMessageParams{
		ChatID: u.Message.Chat.ID,
		Text:   "Удалить все записи, аптечку и напоминания? Восстановить их будет нельзя.",
		ReplyMarkup: &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{{
			{Text: "Да, удалить всё", CallbackData: deletePrefix + "yes"},
			{Text: "Отмена", CallbackData: deletePrefix + "no"},
		}}},
	})
	if err != nil {
		b.log.Warn("delete prompt", "err", err)
	}
}

func (b *Bot) onDeleteConfirm(ctx context.Context, api *tgbot.Bot, u *models.Update) {
	cq := u.CallbackQuery
	text := "Хорошо, ничего не удаляю."

	if cq.Data == deletePrefix+"yes" {
		text = "Готово: все ваши данные удалены. Если захотите вернуться, просто откройте дневник."

		if err := db.New(b.pool).DeleteUser(ctx, cq.From.ID); err != nil {
			b.log.Error("delete user", "err", err)

			text = "Не получилось удалить данные. Попробуйте ещё раз чуть позже."
		}
	}

	_, _ = api.AnswerCallbackQuery(ctx, &tgbot.AnswerCallbackQueryParams{CallbackQueryID: cq.ID})
	b.editOrSend(ctx, cq, text, nil)
}

// editOrSend заменяет текст сообщения с кнопками (старые кнопки пропадают, markup — новые),
// а если это невозможно — отправляет новое сообщение.
func (b *Bot) editOrSend(ctx context.Context, cq *models.CallbackQuery, text string, markup models.ReplyMarkup) {
	if msg := cq.Message.Message; msg != nil {
		_, err := b.api.EditMessageText(ctx, &tgbot.EditMessageTextParams{
			ChatID: msg.Chat.ID, MessageID: msg.ID, Text: text, ReplyMarkup: markup,
		})
		if err == nil {
			return
		}
	}

	_, _ = b.api.SendMessage(ctx, &tgbot.SendMessageParams{ChatID: cq.From.ID, Text: text, ReplyMarkup: markup})
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }
