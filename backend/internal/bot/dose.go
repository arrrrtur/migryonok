package bot

import (
	"context"
	"errors"
	"strings"
	"time"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/jackc/pgx/v5"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/journal"
	"github.com/arrrrtur/migryonok/backend/internal/reminders"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// Ответы на напоминание «раз в N дней»: dose:<medID>:<action>.
const (
	doseDone     = "done"
	doseTomorrow = "tomorrow"
	doseEarlier  = "earlier"
	doseOnPrefix = "on:" // on:YYYY-MM-DD — укол был в эту дату

	// doseMaxAgo — насколько давно можно отметить укол из чата.
	doseMaxAgo = 31
)

func doseData(medID int64, action string) string { return dosePrefix + itoa(medID) + ":" + action }

// dose — напоминание об уколе: накануне без кнопок, в день приёма — с ответами.
func (b *Bot) dose(r db.Reminder, m db.Medication, p *tgbot.SendMessageParams) {
	loc := loadLocation(r.Tz)
	med := medTitle(m.Name, m.DefaultDose)

	day, eve := reminders.DoseDay(r.NextFireAt, loc, *r.DueOn, int(*r.IntervalDays))
	if eve {
		p.Text = doseEveText(med, r.LastDoseOn, day.AddDate(0, 0, -1))
		return
	}

	p.Text = doseDayText(med)
	p.ReplyMarkup = keyboard([]models.InlineKeyboardButton{
		{Text: "Сделал(а)", CallbackData: doseData(m.ID, doseDone)},
		{Text: "Завтра", CallbackData: doseData(m.ID, doseTomorrow)},
		{Text: "Сделал(а) раньше", CallbackData: doseData(m.ID, doseEarlier)},
	})
}

func (b *Bot) onDose(ctx context.Context, api *tgbot.Bot, u *models.Update) {
	cq := u.CallbackQuery
	_, _ = api.AnswerCallbackQuery(ctx, &tgbot.AnswerCallbackQueryParams{CallbackQueryID: cq.ID})

	medID, action, ok := parseIDData(cq.Data, dosePrefix)
	if !ok {
		return
	}

	q := db.New(b.pool)

	usr, err := q.GetUser(ctx, cq.From.ID)
	if err != nil {
		return
	}

	now := time.Now().UTC()
	today := diary.LocalDate(now, loadLocation(usr.Tz))

	if action == doseEarlier {
		b.editOrSend(ctx, cq, doseEarlierPrompt, b.earlierKeyboard(medID, today))
		return
	}

	reply, err := b.applyDose(ctx, usr, medID, action, now, today)

	switch {
	case errors.Is(err, errSkip):
		b.editOrSend(ctx, cq, doseGoneReply, nil)
	case err != nil:
		b.log.Error("dose answer", "err", err)
		b.editOrSend(ctx, cq, doseErrorReply, nil)
	default:
		b.editOrSend(ctx, cq, reply, nil)
	}
}

// earlierKeyboard — «Вчера», «2 дня назад», «3 дня назад» и «Другая дата» в Mini App.
func (b *Bot) earlierKeyboard(medID int64, today time.Time) models.ReplyMarkup {
	var row []models.InlineKeyboardButton

	for ago := 1; ago < len(doseAgo); ago++ {
		day := today.AddDate(0, 0, -ago).Format(time.DateOnly)
		row = append(row, models.InlineKeyboardButton{Text: doseAgo[ago], CallbackData: doseData(medID, doseOnPrefix+day)})
	}

	return keyboard(row, b.webAppButton("Другая дата", "kit-"+itoa(medID)))
}

// applyDose в одной транзакции записывает укол (или перенос на завтра) и пересчитывает
// расписание. errSkip — напоминания «раз в N дней» для лекарства больше нет.
func (b *Bot) applyDose(ctx context.Context, usr db.User, medID int64, action string, now, today time.Time) (string, error) {
	day, taken, err := doseDay(action, today)
	if err != nil {
		return "", err
	}

	tx, err := b.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // после Commit no-op

	q := db.New(tx)

	rem, err := q.LockMedicationReminder(ctx, db.LockMedicationReminderParams{UserID: usr.ID, MedicationID: &medID})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && rem.IntervalDays == nil {
		return "", errSkip
	}

	if err != nil {
		return "", err
	}

	loc := loadLocation(rem.Tz)
	due := today.AddDate(0, 0, 1) // «Завтра»

	if taken {
		lt, err := reminders.FromPgTime(rem.LocalTime)
		if err != nil {
			return "", err
		}

		at := now
		if !day.Equal(today) {
			at = reminders.At(day, lt, loc)
		}

		if _, _, err := journal.Take(ctx, q, usr.ID, rem.Tz, journal.Intake{
			MedicationID: medID, TakenAt: at, Qty: 1, Tap: true,
		}); err != nil {
			return "", err
		}

		rem.LastDoseOn = &day
		due = reminders.DueAfter(day, int(*rem.IntervalDays))
	}

	rem.DueOn = &due

	next, err := reminders.NextFor(rem, now)
	if err != nil {
		return "", err
	}

	if err := q.SetReminderDose(ctx, db.SetReminderDoseParams{
		ID: rem.ID, LastDoseOn: rem.LastDoseOn, DueOn: &due, NextFireAt: next,
	}); err != nil {
		return "", err
	}

	if err := tx.Commit(ctx); err != nil {
		return "", err
	}

	if !taken {
		return doseTomorrowReply, nil
	}

	return doseTakenReply(day, today, due), nil
}

// doseDay разбирает действие: дату укола и записывать ли приём. Дата из кнопки «раньше»
// не может быть в будущем или старше doseMaxAgo дней.
func doseDay(action string, today time.Time) (day time.Time, taken bool, err error) {
	switch {
	case action == doseDone:
		return today, true, nil
	case action == doseTomorrow:
		return today, false, nil
	case strings.HasPrefix(action, doseOnPrefix):
		day, err := time.Parse(time.DateOnly, strings.TrimPrefix(action, doseOnPrefix))
		if err != nil || day.After(today) || day.Before(today.AddDate(0, 0, -doseMaxAgo)) {
			return time.Time{}, false, errBadDoseDate
		}

		return day, true, nil
	default:
		return time.Time{}, false, errBadDoseDate
	}
}

var errBadDoseDate = errors.New("bot: bad dose date")
