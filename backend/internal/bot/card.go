package bot

import (
	"context"
	"errors"
	"strings"
	"time"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/arrrrtur/migryonok/backend/internal/journal"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// loadCard читает приступ и всё, что показывает его карточка.
func loadCard(ctx context.Context, q *db.Queries, usr db.User, attackID int64, now time.Time) (card, error) {
	c := card{now: now, loc: loadLocation(usr.Tz)}

	var err error
	if c.attack, err = q.GetAttack(ctx, db.GetAttackParams{ID: attackID, UserID: usr.ID}); err != nil {
		return c, err
	}

	last, err := q.LastReading(ctx, attackID)
	if errors.Is(err, pgx.ErrNoRows) {
		last, err = db.AttackReading{Intensity: c.attack.Intensity, At: c.attack.StartedAt}, nil
	}

	if err != nil {
		return c, err
	}

	c.level = last.Intensity

	if c.intakes, err = q.ListIntakesByAttacks(ctx, []int64{attackID}); err != nil {
		return c, err
	}

	c.meds, err = q.ListMedications(ctx, usr.ID)

	return c, err
}

// markup — кнопки карточки в режиме mode.
func (b *Bot) markup(c card, mode cardMode) models.ReplyMarkup {
	id := c.attack.ID

	switch {
	case journal.Over(c.attack):
		if i, ok := c.unanswered(); ok {
			return keyboard(reliefRow(id, i.ID))
		}

		return keyboard(b.webAppButton("Открыть запись", "record-"+itoa(id)))
	case mode == cardMeds:
		return b.medKeyboard(id, c.meds)
	case mode == cardEnd:
		var rows [][]models.InlineKeyboardButton
		for _, m := range c.endOptions() {
			rows = append(rows, []models.InlineKeyboardButton{cardButton(endLabels[m], actEndAt, id, int64(m))})
		}

		return keyboard(append(rows, []models.InlineKeyboardButton{cardButton("Назад", actBack, id)})...)
	default:
		return keyboard(
			[]models.InlineKeyboardButton{
				cardButton("Легче", actLess, id), cardButton("Так же", actSame, id), cardButton("Сильнее", actMore, id),
			},
			[]models.InlineKeyboardButton{cardButton("💊 Принять лекарство", actMeds, id)},
			[]models.InlineKeyboardButton{cardButton("✅ Прошло", actEnd, id)},
			append(b.webAppButton("Тихий режим", "quiet"), b.webAppButton("Подробнее", "record-"+itoa(id))...),
		)
	}
}

// sendCard присылает карточку новым сообщением; lead — вопрос или пояснение над ней.
func (b *Bot) sendCard(ctx context.Context, chatID int64, c card, lead string, extra ...[]models.InlineKeyboardButton) {
	m, err := b.api.SendMessage(ctx, &tgbot.SendMessageParams{
		ChatID: chatID, Text: withLead(lead, c.text(cardLive)), ReplyMarkup: addRows(b.markup(c, cardLive), extra...),
	})
	if err != nil {
		b.log.Warn("send card", "err", err)
		return
	}

	b.holdCard(ctx, chatID, c.attack.ID, m.ID)
}

// showCard перерисовывает карточку в сообщении с нажатой кнопкой.
func (b *Bot) showCard(ctx context.Context, cq *models.CallbackQuery, c card, mode cardMode) {
	id := b.editOrSend(ctx, cq, c.text(mode), b.markup(c, mode))
	if id != 0 {
		b.holdCard(ctx, cq.From.ID, c.attack.ID, id)
	}
}

// holdCard запоминает сообщение с карточкой приступа и убирает кнопки у прежнего.
func (b *Bot) holdCard(ctx context.Context, chatID, attackID int64, messageID int) {
	old, err := db.New(b.pool).SetAttackCard(ctx, db.SetAttackCardParams{ID: attackID, MessageID: int64(messageID)})
	if err != nil {
		b.log.Warn("hold card", "err", err)
		return
	}

	if old != nil && *old != int64(messageID) {
		// Прежнее сообщение могли удалить: тогда и убирать нечего.
		_, _ = b.api.EditMessageReplyMarkup(ctx, &tgbot.EditMessageReplyMarkupParams{ChatID: chatID, MessageID: int(*old)})
	}
}

func addRows(m models.ReplyMarkup, rows ...[]models.InlineKeyboardButton) models.ReplyMarkup {
	if k, ok := m.(*models.InlineKeyboardMarkup); ok {
		return keyboard(append(k.InlineKeyboard, rows...)...)
	}

	return keyboard(rows...)
}

// onCard — кнопки карточки.
func (b *Bot) onCard(ctx context.Context, api *tgbot.Bot, u *models.Update) {
	t, ok := parseCard(u.CallbackQuery.Data)
	if !ok {
		_, _ = api.AnswerCallbackQuery(ctx, &tgbot.AnswerCallbackQueryParams{CallbackQueryID: u.CallbackQuery.ID})
		return
	}

	b.runCard(ctx, u.CallbackQuery, t)
}

// Кнопки сообщений, отправленных прежними версиями: ведут к тем же действиям карточки.
func (b *Bot) onOldCard(ctx context.Context, api *tgbot.Bot, u *models.Update) {
	t, ok := parseOldCard(u.CallbackQuery.Data)
	if !ok {
		_, _ = api.AnswerCallbackQuery(ctx, &tgbot.AnswerCallbackQueryParams{CallbackQueryID: u.CallbackQuery.ID})
		return
	}

	b.runCard(ctx, u.CallbackQuery, t)
}

// runCard выполняет нажатие и показывает, что получилось.
func (b *Bot) runCard(ctx context.Context, cq *models.CallbackQuery, t cardTap) {
	var (
		c    card
		mode cardMode
		note string
	)

	err := b.inTx(ctx, func(q *db.Queries) error {
		var err error

		c, mode, note, err = b.tapCard(ctx, q, cq.From.ID, t, time.Now().UTC())

		return err
	})

	gone := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !gone {
		b.log.Error("card", "action", t.action, "err", err)

		note = cardErrReply
	}

	_, _ = b.api.AnswerCallbackQuery(ctx, &tgbot.AnswerCallbackQueryParams{CallbackQueryID: cq.ID, Text: note})

	switch {
	case gone:
		b.editOrSend(ctx, cq, checkGoneReply, nil)
	case err == nil:
		b.showCard(ctx, cq, c, mode)
	}
}

// tapCard меняет приступ по нажатию t. note — подсказка поверх чата.
func (b *Bot) tapCard(ctx context.Context, q *db.Queries, userID int64, t cardTap, now time.Time) (c card, mode cardMode, note string, err error) {
	if err := q.LockUser(ctx, userID); err != nil {
		return c, mode, "", err
	}

	usr, err := q.GetUser(ctx, userID)
	if err != nil {
		return c, mode, "", err
	}

	if c, err = loadCard(ctx, q, usr, t.attackID, now); err != nil {
		return c, mode, "", err
	}

	// Приступ закрыли в приложении: показываем итог, менять можно только ответ «помогло?».
	if journal.Over(c.attack) != (t.action == actRelief) {
		return c, cardLive, "", nil
	}

	switch t.action {
	case actLess, actSame, actMore:
		note, err = b.measure(ctx, q, usr, c, t.action, now)
	case actMeds:
		return c, cardMeds, "", nil
	case actMed:
		note, err = b.takeFromCard(ctx, q, usr, c, t.arg, now)
	case actEnd:
		if len(c.endOptions()) > 1 {
			return c, cardEnd, "", nil
		}

		err = finishFromCard(ctx, q, c, now)
	case actEndAt:
		err = finishFromCard(ctx, q, c, later(now.Add(-time.Duration(t.arg)*time.Minute), journal.Seen(c.attack)))
	case actRelief:
		note, err = answerRelief(ctx, q, c, t)
	}

	if err != nil {
		return c, mode, "", err
	}

	c, err = loadCard(ctx, q, usr, t.attackID, now)

	return c, cardLive, note, err
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}

	return b
}

// measure записывает замер: на единицу слабее, такой же или на единицу сильнее последнего.
func (b *Bot) measure(ctx context.Context, q *db.Queries, usr db.User, c card, action string, now time.Time) (note string, err error) {
	level := c.level

	switch {
	case action == actLess && level <= 1:
		return "Если боли больше нет, нажмите «Прошло»", nil
	case action == actLess:
		level--
	case action == actMore && level < 10:
		level++
	}

	if err := journal.Measure(ctx, q, c.attack, now, level, pgtype.UUID{}); err != nil {
		return "", err
	}

	return measuredNote(level), moveCheck(ctx, q, usr, c.attack, now)
}

// moveCheck отсчитывает вопрос «Как голова?» от отметки now; о слишком долгом приступе больше не спрашивает.
func moveCheck(ctx context.Context, q *db.Queries, usr db.User, a db.Attack, now time.Time) error {
	if now.Sub(a.StartedAt) >= attackCheckMaxAge {
		return nil
	}

	at := now.Add(attackCheckDelay)

	n, err := q.MoveAttackCheck(ctx, db.MoveAttackCheckParams{AttackID: &a.ID, NextFireAt: at})
	if err != nil || n > 0 {
		return err
	}

	_, err = q.CreateOneShotReminder(ctx, db.CreateOneShotReminderParams{
		UserID: usr.ID, Kind: kindAttackCheck, Tz: usr.Tz, AttackID: &a.ID, NextFireAt: at,
	})

	return err
}

// takeFromCard записывает приём; medID 0 — «Без лекарства».
func (b *Bot) takeFromCard(ctx context.Context, q *db.Queries, usr db.User, c card, medID int64, now time.Time) (note string, err error) {
	if medID == 0 {
		return "", nil
	}

	name, err := b.takeMed(ctx, q, usr, c.attack.ID, medID, now)
	if err != nil {
		return "", err
	}

	return takenNote(name, now.In(c.loc)), moveCheck(ctx, q, usr, c.attack, now)
}

// finishFromCard закрывает приступ. О свежих приёмах «помогло?» спросит сама карточка, вопрос из
// расписания о них больше не нужен.
func finishFromCard(ctx context.Context, q *db.Queries, c card, at time.Time) error {
	if _, err := journal.Finish(ctx, q, c.attack, at); err != nil {
		return err
	}

	for _, i := range c.intakes {
		if askable(i, at) {
			if err := q.DisableIntakeFollowup(ctx, &i.ID); err != nil {
				return err
			}
		}
	}

	return nil
}

// answerRelief записывает ответ «помогло?» о приёме этого приступа.
func answerRelief(ctx context.Context, q *db.Queries, c card, t cardTap) (note string, err error) {
	for _, i := range c.intakes {
		if i.ID == t.arg {
			_, err = q.SetIntakeRelief(ctx, db.SetIntakeReliefParams{ID: i.ID, UserID: c.attack.UserID, Relief: &t.value})
			return "Записано", err
		}
	}

	return "", nil // приём удалили в приложении
}

// attackQuestion — карточка идущего приступа с вопросом lead вместо напоминания.
func (b *Bot) attackQuestion(ctx context.Context, r db.Reminder, p *tgbot.SendMessageParams, lead func(a db.Attack) string) (sentHook, error) {
	if r.AttackID == nil {
		return nil, errSkip
	}

	q := db.New(b.pool)

	usr, err := q.GetUser(ctx, r.UserID)
	if err != nil {
		return nil, err
	}

	c, err := loadCard(ctx, q, usr, *r.AttackID, time.Now().UTC())
	if errors.Is(err, pgx.ErrNoRows) || err == nil && journal.Over(c.attack) {
		return nil, errSkip
	}

	if err != nil {
		return nil, err
	}

	p.Text = withLead(lead(c.attack), c.text(cardLive))
	p.ReplyMarkup = b.markup(c, cardLive)

	return func(ctx context.Context, messageID int) { b.holdCard(ctx, r.UserID, c.attack.ID, messageID) }, nil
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

		row = append(row, cardButton(strings.TrimSpace(m.Name), actMed, attackID, m.ID))
		if len(row) == 2 {
			rows = append(rows, row)
			row = nil
		}
	}

	rows = append(rows, row, []models.InlineKeyboardButton{cardButton(painNoMed, actMed, attackID, 0)})
	if shown == 0 {
		rows = append(rows, b.webAppButton("Добавить в аптечку", "kit"))
	}

	return keyboard(rows...)
}
