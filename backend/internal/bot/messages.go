package bot

import (
	"context"
	"errors"
	"time"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/jackc/pgx/v5"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/reminders"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

const historyDays = 400

func loadLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}

	return loc
}

// webAppButton — кнопка, открывающая экран Mini App; nil, если адрес не задан.
func (b *Bot) webAppButton(text, screen string) []models.InlineKeyboardButton {
	if link := b.screenURL(screen); link != "" {
		return []models.InlineKeyboardButton{{Text: text, WebApp: &models.WebAppInfo{URL: link}}}
	}

	return nil
}

func keyboard(rows ...[]models.InlineKeyboardButton) models.ReplyMarkup {
	var out [][]models.InlineKeyboardButton

	for _, r := range rows {
		if len(r) > 0 {
			out = append(out, r)
		}
	}

	if len(out) == 0 {
		return nil
	}

	return &models.InlineKeyboardMarkup{InlineKeyboard: out}
}

// SendReminder реализует reminders.Sender.
func (b *Bot) SendReminder(ctx context.Context, r db.Reminder) error {
	p := &tgbot.SendMessageParams{ChatID: r.UserID}

	var (
		err       error
		afterSend func(context.Context) // что сделать после успешной отправки
	)

	switch r.Kind {
	case "daily_checkin":
		afterSend, err = b.checkin(ctx, r, p)
	case "med_followup":
		err = b.followup(ctx, r, p)
	case "rest_check":
		err = b.restCheck(ctx, r, p)
	case "weekly_summary":
		err = b.weekly(ctx, r, p)
	case "preventive_med":
		err = b.preventive(ctx, r, p)
	case "visit_prep":
		err = b.visitPrep(ctx, r, p)
	case kindAttackCheck:
		err = b.attackCheck(ctx, r, p)
	default:
		p.Text = "Напоминание от Мигрёнка"
	}

	if errors.Is(err, errSkip) {
		return nil
	}

	if err != nil {
		return err
	}

	_, err = b.api.SendMessage(ctx, p)
	if errors.Is(err, tgbot.ErrorForbidden) {
		return reminders.ErrRecipientBlocked
	}

	if err == nil && afterSend != nil {
		afterSend(ctx)
	}

	return err
}

// checkin — «Как голова сегодня?» за дату срабатывания в зоне напоминания. Если перед ней
// 2+ пустых дня, вместо него — вопрос о пропущенных днях (то же одно сообщение в день).
// Если за день уже записан приступ, спрашивать не о чем: сообщение не отправляется.
func (b *Bot) checkin(ctx context.Context, r db.Reminder, p *tgbot.SendMessageParams) (func(context.Context), error) {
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

	p.Text = "Как голова сегодня?"
	p.ReplyMarkup = keyboard(b.todayRows(day)...)

	return nil, nil
}

// dayAttack — первый приступ за локальную дату day.
func (b *Bot) dayAttack(ctx context.Context, userID int64, day time.Time) (db.Attack, bool, error) {
	as, err := db.New(b.pool).ListAttacksByDates(ctx, db.ListAttacksByDatesParams{UserID: userID, FromDate: day, ToDate: day})
	if err != nil || len(as) == 0 {
		return db.Attack{}, false, err
	}

	return as[0], true, nil
}

// todayRows — кнопки ответа «Не болит / Немного / Сильно» за day и «Записать подробно».
func (b *Bot) todayRows(day time.Time) [][]models.InlineKeyboardButton {
	return [][]models.InlineKeyboardButton{
		{
			{Text: "Не болит", CallbackData: checkinData(answerNone, day)},
			{Text: "Немного", CallbackData: checkinData(answerMild, day)},
			{Text: "Сильно", CallbackData: checkinData(answerStrong, day)},
		},
		b.webAppButton("Записать подробно", "record"),
	}
}

func (b *Bot) onCheckin(ctx context.Context, api *tgbot.Bot, u *models.Update) {
	cq := u.CallbackQuery
	_, _ = api.AnswerCallbackQuery(ctx, &tgbot.AnswerCallbackQueryParams{CallbackQueryID: cq.ID})

	answer, day, ok := parseCheckin(cq.Data)
	if !ok {
		return
	}

	q := db.New(b.pool)

	if answer == answerNone && b.replyPainDay(ctx, cq, q, day) {
		return
	}

	err := q.UpsertDayLog(ctx, db.UpsertDayLogParams{UserID: cq.From.ID, LocalDate: day, HadHeadache: answer != answerNone})
	if err != nil {
		b.log.Error("checkin", "err", err)
		b.editOrSend(ctx, cq, "Не получилось записать ответ. Откройте дневник, чтобы отметить день.", nil)

		return
	}

	if answer == answerNone {
		b.onCheckinNone(ctx, cq, q, day)
		return
	}

	var quiet []models.InlineKeyboardButton
	if answer == answerStrong {
		quiet = b.webAppButton("Тихий режим", "quiet")
	}

	b.editOrSend(ctx, cq, checkinReply(answer, 0), keyboard(b.webAppButton("Записать подробно", "record"), quiet))
}

// replyPainDay — «Не болит» за день, где уже записан приступ: день не перезаписываем, честно
// говорим, что приступ есть. false — приступа нет (или его не удалось проверить), ответ обычный.
func (b *Bot) replyPainDay(ctx context.Context, cq *models.CallbackQuery, q *db.Queries, day time.Time) bool {
	a, found, err := b.dayAttack(ctx, cq.From.ID, day)
	if err != nil {
		b.log.Warn("checkin: day attack", "err", err)
	}

	if !found {
		return false
	}

	tz := a.Tz
	if u, err := q.GetUser(ctx, cq.From.ID); err == nil {
		tz = u.Tz
	}

	b.editOrSend(ctx, cq, checkinPainDay(a.StartedAt.In(loadLocation(tz)), int(a.Intensity)), keyboard(b.webAppButton("Открыть календарь", "calendar")))

	return true
}

// onCheckinNone — «Не болит»: серия без боли и, если не выключено, вопрос о сне.
func (b *Bot) onCheckinNone(ctx context.Context, cq *models.CallbackQuery, q *db.Queries, day time.Time) {
	u, err := q.GetUser(ctx, cq.From.ID)
	if err != nil {
		b.editOrSend(ctx, cq, checkinReply(answerNone, 0), nil)
		return
	}

	text := checkinReply(answerNone, b.streak(ctx, q, u))
	if !u.NotifyCheckinFactors {
		b.editOrSend(ctx, cq, text, nil)
		return
	}

	b.editOrSend(ctx, cq, text+"\n\n"+sleepQuestion, sleepKeyboard(day))
}

// streak — дней без боли подряд на сегодня (как на главной Mini App).
func (b *Bot) streak(ctx context.Context, q *db.Queries, u db.User) int {
	loc := loadLocation(u.Tz)
	today := diary.LocalDate(time.Now(), loc)

	pains, err := q.PainDays(ctx, db.PainDaysParams{UserID: u.ID, FromDate: today.AddDate(0, 0, -historyDays), ToDate: today})
	if err != nil {
		return 0
	}

	logs, _ := q.DayLogs(ctx, db.DayLogsParams{UserID: u.ID, FromDate: today.AddDate(0, 0, -historyDays), ToDate: today})

	var d diary.Days
	for _, p := range pains {
		d.Pains = append(d.Pains, diary.DayPain{Date: p.LocalDate, Intensity: int(p.Intensity)})
	}

	for _, l := range logs {
		d.Logs = append(d.Logs, diary.DayLog{Date: l.LocalDate, HadHeadache: l.HadHeadache})
	}

	return diary.Streak(d.PainByDay(), today, diary.LocalDate(u.CreatedAt, loc))
}

// followup — «Вы приняли … Помогло?» через 2 часа после приёма.
func (b *Bot) followup(ctx context.Context, r db.Reminder, p *tgbot.SendMessageParams) error {
	if r.MedIntakeID == nil {
		return errSkip
	}

	i, err := db.New(b.pool).GetIntake(ctx, db.GetIntakeParams{ID: *r.MedIntakeID, UserID: r.UserID})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && i.Relief != nil {
		return errSkip // приём удалён или ответ уже дан в приложении
	}

	if err != nil {
		return err
	}

	p.Text = followupText(i.MedicationName, i.Dose, i.TakenAt.In(loadLocation(r.Tz)))

	var row []models.InlineKeyboardButton
	for _, v := range []string{"full", "partial", "none"} {
		row = append(row, models.InlineKeyboardButton{Text: reliefAnswers[v], CallbackData: reliefPrefix + itoa(i.ID) + ":" + v})
	}

	p.ReplyMarkup = keyboard(row)

	return nil
}

func (b *Bot) onRelief(ctx context.Context, api *tgbot.Bot, u *models.Update) {
	cq := u.CallbackQuery
	_, _ = api.AnswerCallbackQuery(ctx, &tgbot.AnswerCallbackQueryParams{CallbackQueryID: cq.ID})

	id, relief, ok := parseIDData(cq.Data, reliefPrefix)
	if _, known := reliefAnswers[relief]; !ok || !known {
		return
	}

	q := db.New(b.pool)

	i, err := q.GetIntake(ctx, db.GetIntakeParams{ID: id, UserID: cq.From.ID})
	if err == nil {
		err = q.UpdateIntake(ctx, db.UpdateIntakeParams{ID: id, UserID: cq.From.ID, Qty: i.Qty, Relief: &relief})
	}

	if err == nil {
		err = q.DisableIntakeFollowup(ctx, &id)
	}

	if err != nil {
		b.log.Error("relief", "err", err)
		b.editOrSend(ctx, cq, "Не получилось записать ответ. Отметьте его в дневнике.", nil)

		return
	}

	b.editOrSend(ctx, cq, reliefReply(relief, i.MedicationName), nil)
}

// weekly — итоги последних 7 дней.
func (b *Bot) weekly(ctx context.Context, r db.Reminder, p *tgbot.SendMessageParams) error {
	q := db.New(b.pool)
	today := diary.LocalDate(r.NextFireAt, loadLocation(r.Tz))
	from := today.AddDate(0, 0, -6)

	pains, err := q.PainDays(ctx, db.PainDaysParams{UserID: r.UserID, FromDate: from, ToDate: today})
	if err != nil {
		return err
	}

	intakes, err := q.IntakeDays(ctx, db.IntakeDaysParams{UserID: r.UserID, FromDate: from, ToDate: today})
	if err != nil {
		return err
	}

	logs, err := q.DayLogs(ctx, db.DayLogsParams{UserID: r.UserID, FromDate: from, ToDate: today})
	if err != nil {
		return err
	}

	var d diary.Days
	for _, x := range pains {
		d.Pains = append(d.Pains, diary.DayPain{Date: x.LocalDate, Intensity: int(x.Intensity)})
	}

	for _, x := range intakes {
		d.Intakes = append(d.Intakes, diary.DayIntake{Date: x.LocalDate, Kind: x.Kind})
	}

	for _, x := range logs {
		d.Logs = append(d.Logs, diary.DayLog{Date: x.LocalDate, HadHeadache: x.HadHeadache})
	}

	s := diary.Summarize(d, from, today)
	p.Text = weeklyText(s.PainDays, s.AvgIntensity, s.MedDays)
	p.ReplyMarkup = keyboard(b.webAppButton("Открыть дневник", "today"))

	return nil
}

// preventive — «Время принять …» с кнопкой «Принял».
func (b *Bot) preventive(ctx context.Context, r db.Reminder, p *tgbot.SendMessageParams) error {
	if r.MedicationID == nil {
		return errSkip
	}

	m, err := db.New(b.pool).GetMedication(ctx, db.GetMedicationParams{ID: *r.MedicationID, UserID: r.UserID})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && m.Archived {
		return errSkip
	}

	if err != nil {
		return err
	}

	if r.IntervalDays != nil && r.DueOn != nil {
		b.dose(r, m, p)
		return nil
	}

	p.Text = "Время принять " + m.Name + " 💊"
	p.ReplyMarkup = keyboard([]models.InlineKeyboardButton{{Text: "Принял", CallbackData: preventivePrefix + itoa(m.ID)}})

	return nil
}

func (b *Bot) onPreventiveTaken(ctx context.Context, api *tgbot.Bot, u *models.Update) {
	cq := u.CallbackQuery
	_, _ = api.AnswerCallbackQuery(ctx, &tgbot.AnswerCallbackQueryParams{CallbackQueryID: cq.ID})

	id, _, ok := parseIDData(cq.Data, preventivePrefix)
	if !ok {
		return
	}

	q := db.New(b.pool)

	usr, err := q.GetUser(ctx, cq.From.ID)
	if err != nil {
		return
	}

	now := time.Now().UTC()

	_, err = q.CreateIntake(ctx, db.CreateIntakeParams{
		UserID: usr.ID, MedicationID: id, TakenAt: now, Tz: usr.Tz,
		LocalDate: diary.LocalDate(now, loadLocation(usr.Tz)), Qty: 1,
	})
	if err != nil {
		b.log.Error("preventive intake", "err", err)
		b.editOrSend(ctx, cq, "Не получилось записать приём. Отметьте его в дневнике.", nil)

		return
	}

	b.editOrSend(ctx, cq, "Записал приём ✓", nil)
}

// visitPrep — за 3 дня до приёма: собрать отчёт и пройти MIDAS.
func (b *Bot) visitPrep(ctx context.Context, r db.Reminder, p *tgbot.SendMessageParams) error {
	v, err := db.New(b.pool).GetDoctorVisit(ctx, r.UserID)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !v.VisitAt.After(r.NextFireAt) {
		return errSkip // дату удалили или перенесли
	}

	if err != nil {
		return err
	}

	p.Text = visitPrepText(v.VisitAt.In(loadLocation(v.Tz)))
	p.ReplyMarkup = keyboard(b.webAppButton("К врачу", "visit"))

	return nil
}
