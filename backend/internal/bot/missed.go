package bot

import (
	"context"
	"time"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// missedRange — пропущенные дни перед today, о которых ещё не спрашивали. Ошибки не фатальны:
// тогда бот просто задаёт обычный вопрос.
func (b *Bot) missedRange(ctx context.Context, userID int64, today time.Time, loc *time.Location) (from, to time.Time, ok bool) {
	q := db.New(b.pool)

	u, err := q.GetUser(ctx, userID)
	if err != nil {
		b.log.Warn("missed days: user", "err", err)
		return from, to, false
	}

	days, err := q.KnownDays(ctx, db.KnownDaysParams{
		UserID: userID, FromDate: today.AddDate(0, 0, -diary.MaxMissedDays), ToDate: today.AddDate(0, 0, -1),
	})
	if err != nil {
		b.log.Warn("missed days: known", "err", err)
		return from, to, false
	}

	known := make(map[diary.Date]bool, len(days))
	for _, d := range days {
		known[d] = true
	}

	return diary.MissedRange(known, today, diary.LocalDate(u.CreatedAt, loc), u.MissedAskedThrough)
}

// missedQuestion — «Кажется, мы не виделись N дней…»; после отправки дни помечаются спрошенными.
func (b *Bot) missedQuestion(userID int64, from, to time.Time, p *tgbot.SendMessageParams) func(context.Context) {
	p.Text = missedText(from, to)

	var rows [][]models.InlineKeyboardButton

	for _, a := range []string{missedNone, missedPain, missedUnknown} {
		rows = append(rows, []models.InlineKeyboardButton{{
			Text: missedButton(a, diary.DaysBetween(from, to)), CallbackData: missedData(a, from, to),
		}})
	}

	p.ReplyMarkup = keyboard(rows...)

	return func(ctx context.Context) {
		err := db.New(b.pool).SetUserMissedAskedThrough(ctx, db.SetUserMissedAskedThroughParams{ID: userID, MissedAskedThrough: to})
		if err != nil {
			b.log.Warn("missed days: mark asked", "err", err)
		}
	}
}

// onMissed — ответ о пропущенных днях; в том же сообщении — обычный вопрос о сегодняшнем дне.
func (b *Bot) onMissed(ctx context.Context, api *tgbot.Bot, u *models.Update) {
	cq := u.CallbackQuery
	_, _ = api.AnswerCallbackQuery(ctx, &tgbot.AnswerCallbackQueryParams{CallbackQueryID: cq.ID})

	answer, from, to, ok := parseMissed(cq.Data)
	n := diary.DaysBetween(from, to)

	if !ok || n < 1 || n > diary.MaxMissedDays {
		return
	}

	if answer == missedNone {
		_, err := db.New(b.pool).FillPainFreeDays(ctx, db.FillPainFreeDaysParams{UserID: cq.From.ID, FromDate: from, ToDate: to})
		if err != nil {
			b.log.Error("missed days: fill", "err", err)
			b.editOrSend(ctx, cq, "Не получилось записать ответ. Отметьте дни в календаре дневника.", keyboard(b.webAppButton("Открыть календарь", "calendar")))

			return
		}
	}

	var cal []models.InlineKeyboardButton
	if answer == missedPain {
		cal = b.webAppButton("Открыть календарь", "calendar")
	}

	rows := append([][]models.InlineKeyboardButton{cal}, b.todayRows(to.AddDate(0, 0, 1))...)
	b.editOrSend(ctx, cq, missedReply(answer, n), keyboard(rows...))
}
