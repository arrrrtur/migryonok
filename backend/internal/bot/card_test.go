package bot

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/arrrrtur/migryonok/backend/internal/reminders"
	"github.com/arrrrtur/migryonok/backend/internal/storage"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

func TestParseCard(t *testing.T) {
	good := map[string]cardTap{
		"card:less:7":        {action: actLess, attackID: 7},
		"card:med:7:0":       {action: actMed, attackID: 7},
		"card:endat:7:30":    {action: actEndAt, attackID: 7, arg: 30},
		"card:help:7:9:full": {action: actRelief, attackID: 7, arg: 9, value: "full"},
	}
	for data, want := range good {
		if got, ok := parseCard(data); !ok || got != want {
			t.Errorf("%s: %+v %v", data, got, ok)
		}
	}

	for _, bad := range []string{
		"card:less", "card:less:0", "card:less:7:1", "card:med:7", "card:med:7:-1", "card:endat:7:45",
		"card:help:7:9:maybe", "card:what:7", "card:",
	} {
		if _, ok := parseCard(bad); ok {
			t.Errorf("%q must not parse", bad)
		}
	}

	old := map[string]string{
		"pmed:7:3": "card:med:7:3", "achk:still:7": "card:same:7", "achk:end:7": "card:end:7", "attack:end:7": "card:end:7",
	}
	for data, same := range old {
		got, ok := parseOldCard(data)
		if want, _ := parseCard(same); !ok || got != want {
			t.Errorf("%s: %+v %v", data, got, ok)
		}
	}
}

func TestCardText(t *testing.T) {
	msk, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}

	at := func(day, h, m int) time.Time { return time.Date(2026, 12, day, h, m, 0, 0, msk).UTC() }
	med := func(taken time.Time, relief *string) db.ListIntakesByAttacksRow {
		return db.ListIntakesByAttacksRow{MedicationName: "Суматриптан", Dose: "50 мг", MedicationKind: "triptan", Qty: 1, TakenAt: taken, Relief: relief}
	}

	live := card{
		attack: db.Attack{ID: 7, StartedAt: at(4, 14, 20), Intensity: 8, SeenAt: new(at(4, 16, 21))}, level: 6,
		intakes: []db.ListIntakesByAttacksRow{med(at(4, 14, 21), nil)}, now: at(4, 16, 40), loc: msk,
	}
	if got, want := live.text(cardLive), "Болит 2 ч 20 мин, сейчас 6\nНачалось в 14:20, максимум 8\n💊 Суматриптан 50 мг в 14:21\nПоследняя отметка в 16:21"; got != want {
		t.Errorf("идёт:\n%s\nжду:\n%s", got, want)
	}

	if got := live.endOptions(); len(got) != 1 {
		t.Errorf("отметка была 19 минут назад, а вариантов %v", got)
	}

	live.now = at(4, 18, 30)
	if got := fmt.Sprint(live.endOptions()); got != "[0 30 60]" {
		t.Errorf("отметка была 2 часа назад, а варианты %v", got)
	}

	over := live
	over.now, over.attack.EndedAt = at(5, 9, 0), new(at(5, 1, 0))
	over.intakes = []db.ListIntakesByAttacksRow{med(at(4, 14, 21), new("partial")), med(at(4, 23, 0), nil)}

	want := "Приступ закончился 🌿\n4 декабря в 14:20 – 5 декабря в 01:00, 10 ч 40 мин, максимум 8\n" +
		"💊 Суматриптан 50 мг 4 декабря в 14:21, помогло частично\n💊 Суматриптан 50 мг 4 декабря в 23:00\n\n" +
		"Помогло ли лекарство: суматриптан 50 мг?"
	if got := over.text(cardLive); got != want {
		t.Errorf("закончился:\n%s\nжду:\n%s", got, want)
	}

	over.attack.EndedAt, over.attack.EndUnknown = nil, true
	if got := over.text(cardLive); !strings.Contains(got, "Когда он закончился, неизвестно") || strings.Contains(got, "Помогло ли") {
		t.Errorf("конец неизвестен:\n%s", got)
	}
}

// chat — переписка с ботом: вместо Telegram сервер, который хранит сообщения.
type chat struct {
	t        *testing.T
	b        *Bot
	pool     *pgxpool.Pool
	userID   int64
	texts    map[int]string
	buttons  map[int]map[string]string // сообщение → подпись → callback
	last     int
	notes    []string
	stickers int
}

func newChat(t *testing.T, userID int64) *chat {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()

	pool, err := storage.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	if err := storage.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	cleanup := func() { _, _ = pool.Exec(ctx, "DELETE FROM users WHERE id = $1", userID) }
	cleanup()
	t.Cleanup(cleanup)

	c := &chat{t: t, pool: pool, userID: userID, texts: map[int]string{}, buttons: map[int]map[string]string{}}

	srv := httptest.NewServer(http.HandlerFunc(c.serve))
	t.Cleanup(srv.Close)

	c.b, err = New(Options{
		Token: "1:test", Pool: pool, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		telegram: []tgbot.Option{tgbot.WithServerURL(srv.URL), tgbot.WithSkipGetMe(), tgbot.WithNotAsyncHandlers()},
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = db.New(pool).UpsertUser(ctx, db.UpsertUserParams{ID: userID, FirstName: "T", Locale: "ru", Tz: "Europe/Moscow"})
	if err != nil {
		t.Fatal(err)
	}

	return c
}

func (c *chat) serve(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseMultipartForm(1 << 20)
	method := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]

	var id int

	switch method {
	case "sendMessage", "sendSticker":
		c.last++
		id = c.last

		if method == "sendSticker" {
			c.stickers++
		}
	case "editMessageText", "editMessageReplyMarkup":
		_, _ = fmt.Sscan(r.FormValue("message_id"), &id)
	case "answerCallbackQuery":
		c.notes = append(c.notes, r.FormValue("text"))
	}

	if text := r.FormValue("text"); id != 0 && text != "" {
		c.texts[id] = text
	}

	if id != 0 {
		var k models.InlineKeyboardMarkup

		_ = json.Unmarshal([]byte(r.FormValue("reply_markup")), &k)

		c.buttons[id] = map[string]string{}

		for _, row := range k.InlineKeyboard {
			for _, b := range row {
				c.buttons[id][b.Text] = b.CallbackData
			}
		}

		_, _ = fmt.Fprintf(w, `{"ok":true,"result":{"message_id":%d,"date":1,"chat":{"id":%d,"type":"private"}}}`, id, c.userID)

		return
	}

	_, _ = io.WriteString(w, `{"ok":true,"result":true}`)
}

func (c *chat) say(text string, at time.Time) {
	c.b.api.ProcessUpdate(context.Background(), &models.Update{Message: &models.Message{
		ID: 1, Text: text, Date: int(at.Unix()), From: &models.User{ID: c.userID}, Chat: models.Chat{ID: c.userID, Type: models.ChatTypePrivate},
	}})
}

func (c *chat) callback(messageID int, data string) {
	c.b.api.ProcessUpdate(context.Background(), &models.Update{CallbackQuery: &models.CallbackQuery{
		ID: "q", From: models.User{ID: c.userID}, Data: data,
		Message: models.MaybeInaccessibleMessage{Message: &models.Message{
			ID: messageID, Date: 1, Chat: models.Chat{ID: c.userID, Type: models.ChatTypePrivate},
		}},
	}})
}

// tap нажимает кнопку последнего сообщения.
func (c *chat) tap(button string) {
	c.t.Helper()

	data := c.buttons[c.last][button]
	if data == "" {
		c.t.Fatalf("нет кнопки %q под «%s»: %v", button, c.texts[c.last], c.buttons[c.last])
	}

	c.callback(c.last, data)
}

func (c *chat) shows(want string) {
	c.t.Helper()

	if !strings.Contains(c.texts[c.last], want) {
		c.t.Errorf("нет %q в сообщении:\n%s", want, c.texts[c.last])
	}
}

func (c *chat) exec(sql string, args ...any) {
	c.t.Helper()

	if _, err := c.pool.Exec(context.Background(), sql, args...); err != nil {
		c.t.Fatal(err)
	}
}

func (c *chat) number(sql string) int {
	c.t.Helper()

	var n int
	if err := c.pool.QueryRow(context.Background(), sql, c.userID).Scan(&n); err != nil {
		c.t.Fatal(err)
	}

	return n
}

func TestCardInChat(t *testing.T) {
	c := newChat(t, 920010)
	q := db.New(c.pool)
	ctx := context.Background()

	med, err := q.CreateMedication(ctx, db.CreateMedicationParams{UserID: c.userID, Name: "Суматриптан", Class: "triptan"})
	if err != nil {
		t.Fatal(err)
	}

	c.say("🤕 Болит", time.Now().Add(-3*time.Hour))
	c.tap("7")
	c.shows("Что приняли?")

	first := c.last

	c.tap("Суматриптан")
	c.shows("Болит 3 ч, сейчас 7")
	c.shows("💊 Суматриптан в ")

	// Приём был сразу, прошло время: дальше отметки не исправляют прежние.
	c.exec("UPDATE med_intakes SET taken_at = now() - interval '2 hours' WHERE user_id = $1", c.userID)
	c.exec("UPDATE attacks SET seen_at = now() - interval '2 hours' WHERE user_id = $1", c.userID)

	c.tap("Легче")
	c.shows("сейчас 6")
	c.shows("максимум 7")

	if c.last != first {
		t.Error("карточка меняется на месте, а пришло новое сообщение")
	}

	if n := c.number("SELECT count(*) FROM reminders WHERE user_id = $1 AND kind = 'attack_check' AND enabled"); n != 1 {
		t.Errorf("вопросов «как голова?»: %d", n)
	}

	// Вопрос через 2 часа — новая карточка, у прежней кнопок нет.
	attackID := int64(c.number("SELECT id FROM attacks WHERE user_id = $1"))

	err = c.b.SendReminder(ctx, db.Reminder{UserID: c.userID, Kind: kindAttackCheck, AttackID: &attackID, NextFireAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}

	c.shows("Прошло 3 часа. Как голова?\n\nБолит")

	if c.last == first || len(c.buttons[first]) != 0 {
		t.Errorf("кнопки прежней карточки: %v", c.buttons[first])
	}

	// Полчаса и час назад приступ ещё шёл: последняя отметка только что.
	c.exec("UPDATE attacks SET seen_at = now() - interval '100 minutes' WHERE user_id = $1", c.userID)
	c.tap("✅ Прошло")
	c.shows("Когда прошло?")

	if _, ok := c.buttons[c.last]["3 часа назад"]; ok {
		t.Error("3 часа назад приступ ещё шёл")
	}

	c.tap("Час назад")
	c.shows("Приступ закончился")
	c.shows("Помогло ли лекарство: суматриптан?")

	end := c.number("SELECT extract(epoch FROM now() - ended_at)::int FROM attacks WHERE user_id = $1")
	if end < 3590 || end > 3630 {
		t.Errorf("конец %d секунд назад", end)
	}

	c.tap("Частично")
	c.shows("Суматриптан")
	c.shows("помогло частично")

	// Старая кнопка закрытого приступа ничего не меняет, карточка показывает итог.
	c.callback(c.last, "achk:still:"+itoa(attackID))
	c.shows("Приступ закончился")

	if n := c.number("SELECT count(*) FROM attack_readings r JOIN attacks a ON a.id = r.attack_id WHERE a.user_id = $1"); n != 2 {
		t.Errorf("замеров: %d", n)
	}

	// Чужой приступ не виден и не меняется.
	c.callback(c.last, "card:med:"+itoa(attackID+1_000_000)+":"+itoa(med.ID))
	c.shows(checkGoneReply)
}

func TestCardBounds(t *testing.T) {
	c := newChat(t, 920011)

	c.say("Болит", time.Now().Add(-9*time.Hour))
	c.tap("1")
	c.tap(painNoMed)
	c.exec("DELETE FROM reminders WHERE user_id = $1", c.userID)
	c.tap("Легче")
	c.shows("сейчас 1")

	if got := c.notes[len(c.notes)-1]; !strings.Contains(got, "нажмите «Прошло»") {
		t.Errorf("подсказка: %q", got)
	}

	c.tap("Так же")

	if n := c.number("SELECT count(*) FROM reminders WHERE user_id = $1 AND kind = 'attack_check'"); n != 0 {
		t.Error("приступу больше 8 часов, больше не спрашиваем")
	}

	// «Болит» ещё раз: карточка того же приступа, из неё можно начать новый.
	c.say("Болит", time.Now())
	c.shows(painOngoingLead)
	c.tap("Это новый приступ")
	c.tap("5")
	c.shows("сейчас 5")

	if n := c.number("SELECT count(*) FROM attacks WHERE user_id = $1"); n != 2 {
		t.Errorf("приступов: %d", n)
	}

	if c.stickers != 1 {
		t.Errorf("стикеров: %d", c.stickers)
	}
}

func TestCheckinInChat(t *testing.T) {
	c := newChat(t, 920012)
	c.exec("UPDATE users SET notify_checkin_factors = false WHERE id = $1", c.userID)

	c.say("/today", time.Now())
	c.shows(checkinQuestion)
	c.tap("Не болела")
	c.shows("Записал день без боли")
	c.tap("Изменить ответ")
	c.tap("Болела, уже прошло")
	c.shows(checkinPainReply)

	if n := c.number("SELECT count(*) FROM day_logs WHERE user_id = $1 AND had_headache AND answered_at IS NOT NULL"); n != 1 {
		t.Errorf("дней с болью: %d", n)
	}

	c.tap("Изменить ответ")
	c.tap("Болит сейчас")
	c.tap("4")
	c.shows("Что приняли?")
	c.say("/today", time.Now())
	c.shows("сейчас 4")

	if c.stickers != 0 {
		t.Error("стикер приходит только на «Болит»")
	}
}

func TestHabitInChat(t *testing.T) {
	c := newChat(t, 920013)
	ctx := context.Background()
	q := db.New(c.pool)

	c.exec("UPDATE users SET notify_checkin_factors = false WHERE id = $1", c.userID)

	_, err := q.CreateReminder(ctx, db.CreateReminderParams{
		UserID: c.userID, Kind: kindDailyCheckin, LocalTime: reminders.ToPgTime(reminders.LocalTime{Hour: 20}),
		DaysMask: int16(reminders.EveryDay), Tz: "Europe/Moscow", NextFireAt: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}

	// Десять вечеров подряд ответ около 20:40 по Москве.
	c.exec(`INSERT INTO day_logs (user_id, local_date, had_headache, answered_at)
		SELECT $1, d::date, false, (d::date + time '20:41') AT TIME ZONE 'Europe/Moscow'
		FROM generate_series(current_date - 12, current_date - 3, interval '1 day') d`, c.userID)

	c.say("/today", time.Now())
	c.tap("Не болела")
	c.shows("Чаще всего вы отвечаете около 20:40. Перенести вопрос?")
	c.tap("На 20:40")
	c.shows("буду спрашивать в 20:40")

	rem, err := q.GetUserReminder(ctx, db.GetUserReminderParams{UserID: c.userID, Kind: kindDailyCheckin})
	if err != nil {
		t.Fatal(err)
	}

	if lt, _ := reminders.FromPgTime(rem.LocalTime); lt.String() != "20:40" || !rem.Enabled {
		t.Errorf("вопрос в %s, включён: %v", lt, rem.Enabled)
	}

	// Повторно в ближайшие 60 дней не предлагаем.
	c.exec("UPDATE reminders SET local_time = '19:00' WHERE user_id = $1", c.userID)
	c.say("/today", time.Now())
	c.tap("Не болела")

	if strings.Contains(c.texts[c.last], "Перенести") {
		t.Error("предложение повторилось")
	}
}
