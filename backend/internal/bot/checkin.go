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
	"github.com/arrrrtur/migryonok/backend/internal/reminders"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

const kindDailyCheckin = "daily_checkin"

// checkin — «Как голова сегодня?» за дату срабатывания в зоне напоминания. Если перед ней
// 2+ пустых дня, вместо него — вопрос о пропущенных днях (то же одно сообщение в день).
// Если за день уже записан приступ, спрашивать не о чем: сообщение не отправляется.
func (b *Bot) checkin(ctx context.Context, r db.Reminder, p *tgbot.SendMessageParams) (sentHook, error) {
	loc := loadLocation(r.Tz)
	day := diary.LocalDate(r.NextFireAt, loc)

	_, found, err := b.dayAttack(ctx, r.UserID, day)
	if err != nil {
		b.log.Warn("checkin: day attack", "err", err) // не знаем — спрашиваем как обычно
	}

	if found {
		return nil, errSkip
	}

	if from, to, ok := b.missedRange(ctx, r.UserID, day, loc); ok {
		return b.missedQuestion(r.UserID, from, to, p), nil
	}

	p.Text = checkinQuestion
	p.ReplyMarkup = keyboard(todayRows(day)...)

	return nil, nil
}

// dayAttack — первый приступ за локальную дату day.
func (b *Bot) dayAttack(ctx context.Context, userID int64, day time.Time) (db.Attack, bool, error) {
	as, err := db.New(b.pool).ListAttacksByDates(ctx, db.ListAttacksByDatesParams{UserID: userID, FromDate: day, ToDate: day})
	if err != nil || len(as) == 0 {
		return db.Attack{}, false, err
	}

	return as[0].Attack, true, nil
}

// todayRows — кнопки ответа о дне day.
func todayRows(day time.Time) [][]models.InlineKeyboardButton {
	row := func(text, answer string) []models.InlineKeyboardButton {
		return []models.InlineKeyboardButton{{Text: text, CallbackData: checkinData(answer, day)}}
	}

	return [][]models.InlineKeyboardButton{
		row("Не болела", answerNone), row("Болела, уже прошло", answerPast), row("Болит сейчас", answerNow),
	}
}

func changeRow(day time.Time) []models.InlineKeyboardButton {
	return []models.InlineKeyboardButton{{Text: "Изменить ответ", CallbackData: checkinData(answerAsk, day)}}
}

// onToday — /today: карточка идущего приступа или вопрос о сегодняшнем дне.
func (b *Bot) onToday(ctx context.Context, _ *tgbot.Bot, u *models.Update) {
	m := u.Message
	q := db.New(b.pool)

	usr, err := q.GetUser(ctx, m.From.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		b.send(ctx, m.Chat.ID, painNoUser, b.openAppMarkup("Открыть дневник"))
		return
	}

	if err != nil {
		b.log.Error("today: user", "err", err)
		b.send(ctx, m.Chat.ID, painErrReply, nil)

		return
	}

	now := time.Now().UTC()

	c, ongoing, err := activeCard(ctx, q, usr, now)
	if err != nil {
		b.log.Warn("today: active attack", "err", err)
	}

	if ongoing {
		b.sendCard(ctx, m.Chat.ID, c, "")
		return
	}

	today := diary.LocalDate(now, loadLocation(usr.Tz))

	if a, found, err := b.dayAttack(ctx, usr.ID, today); err == nil && found {
		if c, err := loadCard(ctx, q, usr, a.ID, now); err == nil {
			b.sendCard(ctx, m.Chat.ID, c, "Сегодня уже есть запись.")
			return
		}
	}

	b.send(ctx, m.Chat.ID, checkinQuestion, keyboard(todayRows(today)...))
}

func (b *Bot) onCheckin(ctx context.Context, api *tgbot.Bot, u *models.Update) {
	cq := u.CallbackQuery
	_, _ = api.AnswerCallbackQuery(ctx, &tgbot.AnswerCallbackQueryParams{CallbackQueryID: cq.ID})

	answer, day, ok := parseCheckin(cq.Data)
	if !ok {
		return
	}

	q := db.New(b.pool)

	usr, err := q.GetUser(ctx, cq.From.ID)
	if err != nil {
		b.log.Error("checkin: user", "err", err)
		b.editOrSend(ctx, cq, checkinErrReply, nil)

		return
	}

	now := time.Now().UTC()

	switch answer {
	case answerAsk:
		b.editOrSend(ctx, cq, dayQuestion(day, diary.LocalDate(now, loadLocation(usr.Tz))), keyboard(todayRows(day)...))
		return
	case answerNow:
		b.painFromCheckin(ctx, cq, q, usr, now)
		return
	case answerNone:
		if b.replyPainDay(ctx, cq, usr, day) {
			return
		}
	}

	err = q.AnswerCheckin(ctx, db.AnswerCheckinParams{
		UserID: usr.ID, LocalDate: day, HadHeadache: answer != answerNone, AnsweredAt: now,
	})
	if err != nil {
		b.log.Error("checkin", "err", err)
		b.editOrSend(ctx, cq, checkinErrReply, nil)

		return
	}

	if answer != answerNone {
		b.finalAnswer(ctx, cq, usr, day, checkinPainReply,
			b.webAppButton("Добавить подробности", "day-"+day.Format(time.DateOnly)))

		return
	}

	text := checkinFreeReply(b.streak(ctx, q, usr))
	if usr.NotifyCheckinFactors {
		b.editOrSend(ctx, cq, text+"\n\n"+sleepQuestion, sleepKeyboard(day))
		return
	}

	b.finalAnswer(ctx, cq, usr, day, text)
}

// painFromCheckin — «Болит сейчас»: вопрос о силе в том же сообщении или карточка приступа, если он уже идёт.
// День отметит сам приступ.
func (b *Bot) painFromCheckin(ctx context.Context, cq *models.CallbackQuery, q *db.Queries, usr db.User, now time.Time) {
	c, ongoing, err := activeCard(ctx, q, usr, now)
	if err != nil {
		b.log.Warn("checkin: active attack", "err", err)
	}

	if ongoing {
		b.showCard(ctx, cq, c, cardLive)
		return
	}

	b.editOrSend(ctx, cq, painAskText, scaleKeyboard(now))
}

// replyPainDay — «Не болела» за день, где уже записан приступ: день не перезаписываем, честно
// говорим, что приступ есть. false — приступа нет (или его не удалось проверить), ответ обычный.
func (b *Bot) replyPainDay(ctx context.Context, cq *models.CallbackQuery, usr db.User, day time.Time) bool {
	a, found, err := b.dayAttack(ctx, cq.From.ID, day)
	if err != nil {
		b.log.Warn("checkin: day attack", "err", err)
	}

	if !found {
		return false
	}

	b.editOrSend(ctx, cq, checkinPainDay(a.StartedAt.In(loadLocation(usr.Tz)), int(a.Intensity)),
		keyboard(b.webAppButton("Открыть календарь", "calendar")))

	return true
}

// finalAnswer — последний ответ о дне: его можно изменить. Здесь же, если пора, предложение перенести вопрос.
func (b *Bot) finalAnswer(ctx context.Context, cq *models.CallbackQuery, usr db.User, day time.Time, text string, rows ...[]models.InlineKeyboardButton) {
	rows = append(rows, changeRow(day))

	if asked, habit, ok := b.habit(ctx, usr); ok {
		text += "\n\n" + habitQuestion(habit)
		rows = append(rows, habitRow(asked, habit))
	}

	b.editOrSend(ctx, cq, text, keyboard(rows...))
}

// habitPause — столько дней не предлагаем перенести вопрос ещё раз.
const habitPause = 60

// habit — привычное время ответа, если пора предложить перенести на него вопрос. Предложение сразу
// отмечается сделанным. Ошибки не фатальны: предложим в другой раз.
func (b *Bot) habit(ctx context.Context, usr db.User) (asked, habit reminders.LocalTime, ok bool) {
	loc := loadLocation(usr.Tz)
	today := diary.LocalDate(time.Now(), loc)

	if d := usr.CheckinTimeOfferedOn; d != nil && today.Before(d.AddDate(0, 0, habitPause)) {
		return asked, habit, false
	}

	q := db.New(b.pool)

	rem, err := q.GetUserReminder(ctx, db.GetUserReminderParams{UserID: usr.ID, Kind: kindDailyCheckin})
	if err != nil || !rem.Enabled {
		return asked, habit, false
	}

	asked, err = reminders.FromPgTime(rem.LocalTime)
	if err != nil {
		return asked, habit, false
	}

	rows, err := q.CheckinAnswers(ctx, usr.ID)
	if err != nil {
		b.log.Warn("habit: answers", "err", err)
		return asked, habit, false
	}

	answers := make([]reminders.Answer, len(rows))
	for i, r := range rows {
		answers[i] = reminders.Answer{Day: r.LocalDate, At: r.AnsweredAt}
	}

	habit, ok = reminders.HabitTime(answers, asked, loc)
	if !ok {
		return asked, habit, false
	}

	if err := q.SetCheckinTimeOffered(ctx, db.SetCheckinTimeOfferedParams{ID: usr.ID, OfferedOn: today}); err != nil {
		b.log.Warn("habit: offered", "err", err)
		return asked, habit, false
	}

	return asked, habit, true
}

func habitRow(asked, habit reminders.LocalTime) []models.InlineKeyboardButton {
	return []models.InlineKeyboardButton{
		{Text: "На " + habit.String(), CallbackData: habitPrefix + habit.String()},
		{Text: "Оставить " + asked.String(), CallbackData: habitPrefix + habitKeep},
	}
}

// onHabit — ответ на «Перенести вопрос?».
func (b *Bot) onHabit(ctx context.Context, api *tgbot.Bot, u *models.Update) {
	cq := u.CallbackQuery
	_, _ = api.AnswerCallbackQuery(ctx, &tgbot.AnswerCallbackQueryParams{CallbackQueryID: cq.ID})

	value := strings.TrimPrefix(cq.Data, habitPrefix)
	if value == habitKeep {
		b.editOrSend(ctx, cq, habitKept, nil)
		return
	}

	lt, err := reminders.ParseLocalTime(value)
	if err != nil {
		return
	}

	if err := b.moveCheckin(ctx, cq.From.ID, lt, time.Now().UTC()); err != nil {
		b.log.Error("move checkin", "err", err)
		b.editOrSend(ctx, cq, "Не получилось перенести вопрос. Время можно поменять в настройках уведомлений.",
			keyboard(b.webAppButton("Настройки уведомлений", "notifications")))

		return
	}

	b.editOrSend(ctx, cq, habitMoved(lt), nil)
}

// moveCheckin переносит вечерний вопрос на lt.
func (b *Bot) moveCheckin(ctx context.Context, userID int64, lt reminders.LocalTime, now time.Time) error {
	return b.inTx(ctx, func(q *db.Queries) error {
		rem, err := q.GetUserReminder(ctx, db.GetUserReminderParams{UserID: userID, Kind: kindDailyCheckin})
		if err != nil {
			return err
		}

		rem.LocalTime = reminders.ToPgTime(lt)

		next, err := reminders.NextFor(rem, now)
		if err != nil {
			return err
		}

		_, err = q.UpdateReminderSchedule(ctx, db.UpdateReminderScheduleParams{
			ID: rem.ID, LocalTime: rem.LocalTime, DaysMask: rem.DaysMask, Tz: rem.Tz, NextFireAt: next, Enabled: rem.Enabled,
			IntervalDays: rem.IntervalDays, LastDoseOn: rem.LastDoseOn, DueOn: rem.DueOn,
		})

		return err
	})
}
