package bot

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/jackc/pgx/v5"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/journal"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

const (
	kindAttackCheck = "attack_check"
	medPreventive   = "preventive"
	painNewPrefix   = painPrefix + "new:"
)

// painKeyboard — постоянная кнопка «🤕 Болит» у поля ввода. Дневник открывает кнопка меню.
func painKeyboard() models.ReplyMarkup {
	return &models.ReplyKeyboardMarkup{
		Keyboard:       [][]models.KeyboardButton{{{Text: painButton}}},
		IsPersistent:   true,
		ResizeKeyboard: true,
	}
}

// scaleKeyboard — сила 1–10 в два ряда; started — момент «Болит», начало приступа.
func scaleKeyboard(started time.Time) models.ReplyMarkup {
	rows := make([][]models.InlineKeyboardButton, 2)
	for n := 1; n <= 10; n++ {
		rows[(n-1)/5] = append(rows[(n-1)/5], models.InlineKeyboardButton{Text: strconv.Itoa(n), CallbackData: painData(n, started)})
	}

	return &models.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func (b *Bot) send(ctx context.Context, chatID int64, text string, markup models.ReplyMarkup) {
	if _, err := b.api.SendMessage(ctx, &tgbot.SendMessageParams{ChatID: chatID, Text: text, ReplyMarkup: markup}); err != nil {
		b.log.Warn("send message", "err", err)
	}
}

// onPainText — «🤕 Болит»: стикер и вопрос о силе; если приступ уже идёт — тот же он или новый.
func (b *Bot) onPainText(ctx context.Context, m *models.Message) {
	q := db.New(b.pool)

	u, err := q.GetUser(ctx, m.From.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		b.send(ctx, m.Chat.ID, painNoUser, b.openAppMarkup("Открыть дневник"))
		return
	}

	if err != nil {
		b.log.Error("pain: user", "err", err)
		b.send(ctx, m.Chat.ID, painErrReply, nil)

		return
	}

	started := time.Unix(int64(m.Date), 0).UTC()

	a, err := q.ActiveAttack(ctx, db.ActiveAttackParams{UserID: u.ID, Since: started.Add(-ongoingWindow)})
	if err == nil {
		b.send(ctx, m.Chat.ID, painOngoing(a.StartedAt.In(loadLocation(u.Tz)), int(a.Intensity)), keyboard(
			[]models.InlineKeyboardButton{
				{Text: "Тот же", CallbackData: painSameData},
				{Text: "Новый", CallbackData: painNewPrefix + strconv.FormatInt(started.Unix(), 10)},
			},
		))

		return
	}

	if !errors.Is(err, pgx.ErrNoRows) {
		b.log.Warn("pain: active attack", "err", err)
	}

	b.sendSticker(ctx, m.Chat.ID, moodMedium)
	b.send(ctx, m.Chat.ID, painAskText, scaleKeyboard(started))
}

// onPain — кнопки силы, «Тот же» и «Новый».
func (b *Bot) onPain(ctx context.Context, api *tgbot.Bot, u *models.Update) {
	cq := u.CallbackQuery
	_, _ = api.AnswerCallbackQuery(ctx, &tgbot.AnswerCallbackQueryParams{CallbackQueryID: cq.ID})

	switch {
	case cq.Data == painSameData:
		b.editOrSend(ctx, cq, painSameReply, keyboard(b.webAppButton("Тихий режим", "quiet")))
	case strings.HasPrefix(cq.Data, painNewPrefix):
		ts, err := strconv.ParseInt(strings.TrimPrefix(cq.Data, painNewPrefix), 10, 64)
		if err != nil || ts <= 0 {
			return
		}

		b.editOrSend(ctx, cq, painAskText, scaleKeyboard(time.Unix(ts, 0).UTC()))
	default:
		n, started, ok := parsePain(cq.Data)
		if !ok {
			return
		}

		b.recordPain(ctx, cq, n, started)
	}
}

// recordPain создаёт идущий приступ и вопрос «прошло?» через 2 часа, затем спрашивает о лекарстве.
func (b *Bot) recordPain(ctx context.Context, cq *models.CallbackQuery, n int16, started time.Time) {
	var (
		a    db.Attack
		meds []db.Medication
		usr  db.User
	)

	err := b.inTx(ctx, func(q *db.Queries) error {
		var err error
		if usr, err = q.GetUser(ctx, cq.From.ID); err != nil {
			return err
		}

		if a, err = b.ensureAttack(ctx, q, usr, n, started); err != nil {
			return err
		}

		meds, err = q.ListMedications(ctx, usr.ID)

		return err
	})
	if err != nil {
		b.log.Error("pain: record", "err", err)
		b.editOrSend(ctx, cq, painErrReply, nil)

		return
	}

	text := painRecorded(a.StartedAt.In(loadLocation(usr.Tz)), int(a.Intensity))
	b.editOrSend(ctx, cq, text, b.medKeyboard(a.ID, meds))
}

// ensureAttack — приступ с этим началом; если его ещё нет, создаёт его и вопрос «прошло?».
// Строка пользователя заблокирована: двойное нажатие силы ждёт первое и находит его приступ.
func (b *Bot) ensureAttack(ctx context.Context, q *db.Queries, usr db.User, n int16, started time.Time) (db.Attack, error) {
	if err := q.LockUser(ctx, usr.ID); err != nil {
		return db.Attack{}, err
	}

	a, err := q.AttackByStart(ctx, db.AttackByStartParams{UserID: usr.ID, StartedAt: started})
	if err == nil || !errors.Is(err, pgx.ErrNoRows) {
		return a, err
	}

	loc := loadLocation(usr.Tz)
	now := time.Now().UTC()
	end := journal.ChipEnd(started, started, new(diary.BucketOngoing), now, loc)

	a, _, err = journal.Start(ctx, q, db.CreateAttackParams{
		UserID: usr.ID, StartedAt: started, Tz: usr.Tz, LocalDate: diary.LocalDate(started, loc),
		EndUnknown: end.Unknown, LastDate: end.LastDate, Intensity: n, DurationBucket: end.Bucket, Zones: []byte("[]"), Radiates: []string{},
		Character: []string{}, Symptoms: []string{}, AuraTypes: []string{},
	})
	if err != nil || journal.Over(a) {
		return a, err // уже идёт более поздний приступ: спрашивать «прошло?» не о чем
	}

	_, err = q.CreateOneShotReminder(ctx, db.CreateOneShotReminderParams{
		UserID: usr.ID, Kind: kindAttackCheck, Tz: usr.Tz, AttackID: &a.ID, NextFireAt: now.Add(attackCheckDelay),
	})

	return a, err
}

// medKeyboard — лекарства аптечки (кроме профилактики) по два в ряд и «Без лекарства».
func (b *Bot) medKeyboard(attackID int64, meds []db.Medication) models.ReplyMarkup {
	var (
		rows [][]models.InlineKeyboardButton
		row  []models.InlineKeyboardButton
	)

	shown := 0

	for _, m := range meds {
		if m.Archived || m.Class == medPreventive || shown == maxMedButtons {
			continue
		}

		shown++

		row = append(row, models.InlineKeyboardButton{Text: m.Name, CallbackData: painMedData(attackID, m.ID)})
		if len(row) == 2 {
			rows = append(rows, row)
			row = nil
		}
	}

	rows = append(rows, row, []models.InlineKeyboardButton{{Text: painNoMed, CallbackData: painMedData(attackID, 0)}})
	if shown == 0 {
		rows = append(rows, b.webAppButton("Добавить в аптечку", "kit"))
	}

	return keyboard(rows...)
}

// onPainMed — выбор лекарства: приём к приступу, стикер и «через 2 часа спрошу».
func (b *Bot) onPainMed(ctx context.Context, api *tgbot.Bot, u *models.Update) {
	cq := u.CallbackQuery
	_, _ = api.AnswerCallbackQuery(ctx, &tgbot.AnswerCallbackQueryParams{CallbackQueryID: cq.ID})

	attackID, medID, ok := parsePainMed(cq.Data)
	if !ok {
		return
	}

	q := db.New(b.pool)

	usr, err := q.GetUser(ctx, cq.From.ID)
	if err != nil {
		b.log.Error("pain med: user", "err", err)
		return
	}

	a, err := q.GetAttack(ctx, db.GetAttackParams{ID: attackID, UserID: usr.ID})
	if err != nil {
		b.editOrSend(ctx, cq, checkGoneReply, nil)
		return
	}

	loc := loadLocation(usr.Tz)
	now := time.Now().UTC()

	var name string

	err = b.inTx(ctx, func(q *db.Queries) error {
		var err error

		name, err = b.takeMed(ctx, q, usr, attackID, medID, now)

		return err
	})
	if err != nil {
		b.log.Error("pain med: intake", "err", err)
		b.editOrSend(ctx, cq, "Не получилось записать лекарство. Отметьте его в дневнике.", nil)

		return
	}

	b.editOrSend(ctx, cq, painSummary(a.StartedAt.In(loc), int(a.Intensity), name), nil)

	mood := moodSleep
	if name != "" {
		mood = moodPill
	}

	b.sendSticker(ctx, cq.From.ID, mood)
	b.send(ctx, cq.From.ID, painMedReply(name, now.In(loc)), nil)
}

// takeMed записывает приём к приступу без вопроса «помогло?»: через 2 часа спросим о приступе.
// Возвращает название лекарства, пустое — без лекарства.
func (b *Bot) takeMed(ctx context.Context, q *db.Queries, usr db.User, attackID, medID int64, now time.Time) (string, error) {
	if medID == 0 {
		return "", nil
	}

	m, err := q.GetMedication(ctx, db.GetMedicationParams{ID: medID, UserID: usr.ID})
	if err != nil {
		return "", err
	}

	_, _, err = journal.Take(ctx, q, usr.ID, usr.Tz, journal.Intake{
		MedicationID: m.ID, AttackID: &attackID, TakenAt: now, Qty: 1, Tap: true,
	})

	return m.Name, err
}

// attackCheck — «Прошло 2 часа. Как голова?», если приступ ещё идёт.
func (b *Bot) attackCheck(ctx context.Context, r db.Reminder, p *tgbot.SendMessageParams) error {
	if r.AttackID == nil {
		return errSkip
	}

	a, err := db.New(b.pool).GetAttack(ctx, db.GetAttackParams{ID: *r.AttackID, UserID: r.UserID})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && journal.Over(a) {
		return errSkip
	}

	if err != nil {
		return err
	}

	p.Text = checkText(r.NextFireAt.Sub(a.StartedAt))
	p.ReplyMarkup = keyboard(
		[]models.InlineKeyboardButton{
			{Text: "Прошло", CallbackData: checkData(checkEnd, a.ID)},
			{Text: "Ещё болит", CallbackData: checkData(checkStill, a.ID)},
		},
		b.webAppButton("Подробнее в дневнике", "record-"+itoa(a.ID)),
	)

	return nil
}

// onCheck — ответы «Прошло» и «Ещё болит» на вопрос через 2 часа.
func (b *Bot) onCheck(ctx context.Context, api *tgbot.Bot, u *models.Update) {
	cq := u.CallbackQuery
	_, _ = api.AnswerCallbackQuery(ctx, &tgbot.AnswerCallbackQueryParams{CallbackQueryID: cq.ID})

	answer, attackID, ok := parseCheck(cq.Data)
	if !ok {
		return
	}

	q := db.New(b.pool)

	usr, err := q.GetUser(ctx, cq.From.ID)
	if err != nil {
		b.log.Error("attack check: user", "err", err)
		return
	}

	a, err := q.GetAttack(ctx, db.GetAttackParams{ID: attackID, UserID: usr.ID})
	if err != nil || journal.Over(a) {
		b.dropButtons(ctx, cq)
		b.send(ctx, cq.From.ID, checkGoneReply, nil)

		return
	}

	b.dropButtons(ctx, cq)

	if answer == checkEnd {
		b.endFromCheck(ctx, q, usr, a)
		return
	}

	b.stillFromCheck(ctx, q, usr, a)
}

// endFromCheck закрывает приступ и спрашивает «помогло?» о недавних приёмах без ответа.
func (b *Bot) endFromCheck(ctx context.Context, q *db.Queries, usr db.User, a db.Attack) {
	now := time.Now().UTC()

	ended, err := journal.Finish(ctx, q, a, now)
	if err != nil {
		b.log.Error("attack check: end", "err", err)
		b.send(ctx, usr.ID, "Не получилось сохранить. Отметьте конец приступа в дневнике.", nil)

		return
	}

	if !ended {
		b.send(ctx, usr.ID, checkGoneReply, nil)
		return
	}

	b.sendSticker(ctx, usr.ID, moodNoPain)
	b.send(ctx, usr.ID, checkEndReply(now.In(loadLocation(usr.Tz)), now.Sub(a.StartedAt)), nil)
	b.askRelief(ctx, q, usr, a.ID, now)
}

// reliefPending — приёмы приступа без ответа «помогло?», принятые не раньше reliefWindow до now.
func reliefPending(ctx context.Context, q *db.Queries, attackID int64, now time.Time) ([]db.ListIntakesByAttacksRow, error) {
	intakes, err := q.ListIntakesByAttacks(ctx, []int64{attackID})
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(intakes, func(i db.ListIntakesByAttacksRow) bool {
		return i.Relief != nil || i.MedicationKind == medPreventive || now.Sub(i.TakenAt) > reliefWindow
	}), nil
}

// askRelief задаёт обычный вопрос «Помогло?» о недавних приёмах закончившегося приступа. То, что боль
// прошла, ещё не значит, что помогло лекарство: эффект записывает только ответ пользователя.
func (b *Bot) askRelief(ctx context.Context, q *db.Queries, usr db.User, attackID int64, now time.Time) {
	intakes, err := reliefPending(ctx, q, attackID, now)
	if err != nil {
		b.log.Warn("attack check: intakes", "err", err)
		return
	}

	for _, i := range intakes {
		b.send(ctx, usr.ID, followupText(i.MedicationName, i.Dose, i.TakenAt.In(loadLocation(usr.Tz))), reliefKeyboard(i.ID))

		// Вопрос из расписания о том же приёме больше не нужен.
		if err := q.DisableIntakeFollowup(ctx, &i.ID); err != nil {
			b.log.Warn("attack check: followup", "err", err)
		}
	}
}

// stillFromCheck — «Ещё болит»: спросить ещё раз через 2 часа, если приступ не слишком долгий.
func (b *Bot) stillFromCheck(ctx context.Context, q *db.Queries, usr db.User, a db.Attack) {
	quiet := keyboard(b.webAppButton("Тихий режим", "quiet"))
	now := time.Now().UTC()

	if err := q.TouchAttack(ctx, db.TouchAttackParams{ID: a.ID, At: now}); err != nil {
		b.log.Warn("attack check: touch", "err", err)
	}

	if now.Sub(a.StartedAt) >= attackCheckMaxAge {
		b.send(ctx, usr.ID, checkLongReply, quiet)
		return
	}

	_, err := q.CreateOneShotReminder(ctx, db.CreateOneShotReminderParams{
		UserID: usr.ID, Kind: kindAttackCheck, Tz: usr.Tz, AttackID: &a.ID, NextFireAt: now.Add(attackCheckDelay),
	})
	if err != nil {
		b.log.Error("attack check: again", "err", err)
		b.send(ctx, usr.ID, checkLongReply, quiet)

		return
	}

	b.send(ctx, usr.ID, checkStillReply, quiet)
}

// dropButtons убирает кнопки у сообщения с вопросом: текст вопроса остаётся в истории.
func (b *Bot) dropButtons(ctx context.Context, cq *models.CallbackQuery) {
	if msg := cq.Message.Message; msg != nil {
		_, _ = b.api.EditMessageReplyMarkup(ctx, &tgbot.EditMessageReplyMarkupParams{ChatID: msg.Chat.ID, MessageID: msg.ID})
	}
}

// inTx выполняет fn в транзакции.
func (b *Bot) inTx(ctx context.Context, fn func(q *db.Queries) error) error {
	tx, err := b.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // после Commit вернёт ErrTxClosed, это нормально

	if err := fn(db.New(tx)); err != nil {
		return err
	}

	return tx.Commit(ctx)
}
