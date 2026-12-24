package bot

import (
	"context"
	"errors"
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

	c, ongoing, err := activeCard(ctx, q, u, started)
	if err != nil {
		b.log.Warn("pain: active attack", "err", err)
	}

	if ongoing {
		b.sendCard(ctx, m.Chat.ID, c, painOngoingLead, []models.InlineKeyboardButton{
			{Text: "Это новый приступ", CallbackData: painNewPrefix + strconv.FormatInt(started.Unix(), 10)},
		})

		return
	}

	b.sendSticker(ctx, m.Chat.ID, moodMedium)
	b.send(ctx, m.Chat.ID, painAskText, scaleKeyboard(started))
}

// activeCard — карточка приступа, который идёт в момент now.
func activeCard(ctx context.Context, q *db.Queries, u db.User, now time.Time) (c card, ongoing bool, err error) {
	a, err := q.ActiveAttack(ctx, db.ActiveAttackParams{UserID: u.ID, Since: now.Add(-diary.ActiveWindow)})
	if errors.Is(err, pgx.ErrNoRows) {
		return c, false, nil
	}

	if err != nil {
		return c, false, err
	}

	c, err = loadCard(ctx, q, u, a.ID, time.Now().UTC())

	return c, err == nil, err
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

// recordPain создаёт идущий приступ и вопрос «как голова?» через 2 часа. Сообщение становится карточкой
// приступа и сразу спрашивает о лекарстве.
func (b *Bot) recordPain(ctx context.Context, cq *models.CallbackQuery, n int16, started time.Time) {
	var c card

	err := b.inTx(ctx, func(q *db.Queries) error {
		usr, err := q.GetUser(ctx, cq.From.ID)
		if err != nil {
			return err
		}

		a, err := b.ensureAttack(ctx, q, usr, n, started)
		if err != nil {
			return err
		}

		c, err = loadCard(ctx, q, usr, a.ID, time.Now().UTC())

		return err
	})
	if err != nil {
		b.log.Error("pain: record", "err", err)
		b.editOrSend(ctx, cq, painErrReply, nil)

		return
	}

	b.showCard(ctx, cq, c, cardMeds)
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
