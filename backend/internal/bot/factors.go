package bot

import (
	"context"
	"time"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// sleepKeyboard — «Сколько спали прошлой ночью?» за день чек-ина.
func sleepKeyboard(day time.Time) models.ReplyMarkup {
	var row []models.InlineKeyboardButton
	for _, s := range diary.SleepBuckets {
		row = append(row, models.InlineKeyboardButton{Text: sleepAnswers[s], CallbackData: factorData(factorSleep, string(s), day)})
	}

	return keyboard(row, factorOffRow())
}

// stressKeyboard — «А стресс сегодня?» за день чек-ина.
func stressKeyboard(day time.Time) models.ReplyMarkup {
	var row []models.InlineKeyboardButton
	for _, s := range stressOrder {
		row = append(row, models.InlineKeyboardButton{Text: stressAnswers[s].text, CallbackData: factorData(factorStress, s, day)})
	}

	return keyboard(row, factorOffRow())
}

func factorOffRow() []models.InlineKeyboardButton {
	return []models.InlineKeyboardButton{{Text: "Пропустить и больше не спрашивать", CallbackData: factorOffData}}
}

const factorsReply = "Спасибо, записал. Сон и стресс видны в календаре дневника 🌿"

// onFactor — ответы о сне и стрессе и «больше не спрашивать».
func (b *Bot) onFactor(ctx context.Context, api *tgbot.Bot, u *models.Update) {
	cq := u.CallbackQuery
	_, _ = api.AnswerCallbackQuery(ctx, &tgbot.AnswerCallbackQueryParams{CallbackQueryID: cq.ID})

	q := db.New(b.pool)

	if cq.Data == factorOffData {
		text := "Хорошо, больше не спрашиваю. Включить можно в настройках уведомлений."

		if err := q.SetUserCheckinFactors(ctx, db.SetUserCheckinFactorsParams{ID: cq.From.ID, NotifyCheckinFactors: false}); err != nil {
			b.log.Error("factors off", "err", err)

			text = "Не получилось сохранить. Выключить вопросы можно в настройках уведомлений."
		}

		b.editOrSend(ctx, cq, text, keyboard(b.webAppButton("Настройки уведомлений", "notifications")))

		return
	}

	kind, value, day, ok := parseFactor(cq.Data)
	if !ok {
		return
	}

	var err error

	switch kind {
	case factorSleep:
		hours, _ := diary.SleepBucket(value).Hours()

		_, err = q.SetDayLogSleep(ctx, db.SetDayLogSleepParams{UserID: cq.From.ID, LocalDate: day, SleepHours: hours})
		if err == nil {
			b.editOrSend(ctx, cq, "Сон: "+sleepAnswers[diary.SleepBucket(value)]+" ✓\n\nА стресс сегодня?", stressKeyboard(day))
		}
	case factorStress:
		_, err = q.SetDayLogStress(ctx, db.SetDayLogStressParams{UserID: cq.From.ID, LocalDate: day, Stress: stressAnswers[value].level})
		if err == nil {
			usr, uerr := q.GetUser(ctx, cq.From.ID)
			if uerr != nil {
				b.log.Warn("factor: user", "err", uerr)
				b.editOrSend(ctx, cq, factorsReply, nil)

				return
			}

			b.finalAnswer(ctx, cq, usr, day, factorsReply)
		}
	}

	if err != nil {
		b.log.Error("factor", "kind", kind, "err", err)
		b.editOrSend(ctx, cq, "Не получилось записать ответ. Попробуйте ещё раз чуть позже.", nil)
	}
}
