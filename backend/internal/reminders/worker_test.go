package reminders

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/storage"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

type fakeSender struct {
	sent  []int64
	calls int
	err   error
	// onSend — ответ на попытку номер calls вместо err.
	onSend func(call int) error
}

func (f *fakeSender) SendReminder(_ context.Context, r db.Reminder) error {
	f.calls++

	err := f.err
	if f.onSend != nil {
		err = f.onSend(f.calls)
	}

	if err != nil {
		return err
	}

	f.sent = append(f.sent, r.ID)

	return nil
}

// Интеграционный тест. Запуск: TEST_DATABASE_URL=postgres://... go test ./...
func TestWorkerTick(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()

	pool, err := storage.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	if err := storage.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	q := db.New(pool)

	const userID = 900001

	_, _ = pool.Exec(ctx, "DELETE FROM users WHERE id = $1", userID)
	if _, err := q.UpsertUser(ctx, db.UpsertUserParams{ID: userID, FirstName: "T", Locale: "ru", Tz: "Europe/Moscow"}); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 11, 29, 12, 0, 30, 0, time.UTC) // 15:00:30 по Москве
	mk := func(fireAt time.Time) db.Reminder {
		r, err := q.CreateReminder(ctx, db.CreateReminderParams{
			UserID: userID, Kind: "custom", LocalTime: ToPgTime(LocalTime{Hour: 15}),
			DaysMask: int16(EveryDay), Tz: "Europe/Moscow", NextFireAt: fireAt,
		})
		if err != nil {
			t.Fatal(err)
		}

		return r
	}
	due := mk(time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC))
	stale := mk(time.Date(2026, 11, 29, 8, 0, 0, 0, time.UTC)) // опоздали на 4 часа
	future := mk(time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC))

	s := &fakeSender{}

	w := &Worker{Pool: pool, Sender: s, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), BatchSize: 100, Now: func() time.Time { return now }}
	if err := w.Tick(ctx); err != nil {
		t.Fatal(err)
	}

	if len(s.sent) != 1 || s.sent[0] != due.ID {
		t.Fatalf("sent %v, want only %d", s.sent, due.ID)
	}

	list, err := q.ListUserRecurringReminders(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}

	wantNext := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	for _, r := range list {
		if !r.NextFireAt.Equal(wantNext) {
			t.Errorf("reminder %d next_fire_at %s, want %s", r.ID, r.NextFireAt, wantNext)
		}

		switch r.ID {
		case due.ID:
			if r.LastSentAt == nil {
				t.Error("due reminder: last_sent_at not set")
			}
		case stale.ID, future.ID:
			if r.LastSentAt != nil {
				t.Errorf("reminder %d must not be sent", r.ID)
			}
		}
	}

	// Пользователь заблокировал бота: настройки не меняются, остальные сообщения не отправляются.
	refire := func(at time.Time) {
		if _, err := pool.Exec(ctx, "UPDATE reminders SET next_fire_at = $1 WHERE user_id = $2", at, userID); err != nil {
			t.Fatal(err)
		}
	}
	refire(now)

	blocked := &fakeSender{err: ErrRecipientBlocked}
	w.Sender = blocked

	for range 2 {
		if err := w.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}

	if blocked.calls != 1 {
		t.Fatalf("%d calls for a blocked user, want 1", blocked.calls)
	}

	var enabled int

	_ = pool.QueryRow(ctx, "SELECT count(*) FROM reminders WHERE user_id = $1 AND enabled", userID).Scan(&enabled)
	if enabled != 3 {
		t.Fatalf("%d reminders enabled after 403, want 3", enabled)
	}

	// Вернулся через неделю: старое не приходит пачкой, расписание снова действует.
	now = now.AddDate(0, 0, 7)
	s = &fakeSender{}
	w.Sender = s

	refire(now.Add(-24 * time.Hour))

	if n, err := q.ClearBotBlocked(ctx, userID); err != nil || n != 1 {
		t.Fatalf("clear block: %d %v", n, err)
	}

	if err := w.Tick(ctx); err != nil {
		t.Fatal(err)
	}

	if len(s.sent) != 0 {
		t.Fatalf("stale reminders were sent: %v", s.sent)
	}

	now = time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

	if err := w.Tick(ctx); err != nil {
		t.Fatal(err)
	}

	if len(s.sent) != 3 {
		t.Fatalf("after return sent %v, want 3 reminders", s.sent)
	}

	_, _ = pool.Exec(ctx, "DELETE FROM users WHERE id = $1", userID)
}

// Разовые напоминания (без local_time) после отправки выключаются и не переносятся.
func TestWorkerOneShot(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()

	pool, err := storage.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	if err := storage.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	q := db.New(pool)

	const userID = 900002

	_, _ = pool.Exec(ctx, "DELETE FROM users WHERE id = $1", userID)
	defer pool.Exec(ctx, "DELETE FROM users WHERE id = $1", userID) //nolint:errcheck // уборка после теста

	if _, err := q.UpsertUser(ctx, db.UpsertUserParams{ID: userID, FirstName: "T", Locale: "ru", Tz: "Europe/Moscow"}); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 11, 29, 16, 40, 0, 0, time.UTC)

	var attackID int64
	if err := pool.QueryRow(ctx, `INSERT INTO attacks (user_id, started_at, tz, local_date, intensity)
		VALUES ($1, $2, 'Europe/Moscow', '2026-11-29', 6) RETURNING id`, userID, now.Add(-2*time.Hour)).Scan(&attackID); err != nil {
		t.Fatal(err)
	}

	rem, err := q.CreateOneShotReminder(ctx, db.CreateOneShotReminderParams{
		UserID: userID, Kind: "rest_check", Tz: "Europe/Moscow", AttackID: &attackID, NextFireAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}

	s := &fakeSender{}

	w := &Worker{Pool: pool, Sender: s, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), BatchSize: 100, Now: func() time.Time { return now }}
	if err := w.Tick(ctx); err != nil {
		t.Fatal(err)
	}

	var enabled bool

	_ = pool.QueryRow(ctx, "SELECT enabled FROM reminders WHERE id = $1", rem.ID).Scan(&enabled)

	if len(s.sent) != 1 || enabled {
		t.Fatalf("sent %v, enabled %v", s.sent, enabled)
	}
}

// Журнал отправки: сбой до отправки повторяется, неизвестный исход и остановка процесса — нет.
func TestWorkerSendLog(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()

	pool, err := storage.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	if err := storage.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	q := db.New(pool)

	const userID = 900003

	clean := func() { _, _ = pool.Exec(ctx, "DELETE FROM users WHERE id = $1", userID) }

	clean()
	defer clean()

	fire := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name   string
		onSend func(int) error
		// later — через сколько вторая попытка.
		later      time.Duration
		calls      int
		wantStatus string
	}{
		{"временная ошибка", func(n int) error {
			if n == 1 {
				return errors.New("502")
			}

			return nil
		}, time.Minute, 2, "sent"},
		{"ошибка дольше двух часов", func(int) error { return errors.New("502") }, 3 * time.Hour, 1, "failed"},
		{"ответ не дошёл", func(int) error { return ErrUncertain }, time.Minute, 1, "failed"},
		{"неактуально", func(int) error { return ErrNotRelevant }, time.Minute, 1, "skipped"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clean()

			if _, err := q.UpsertUser(ctx, db.UpsertUserParams{ID: userID, FirstName: "T", Locale: "ru", Tz: "Europe/Moscow"}); err != nil {
				t.Fatal(err)
			}

			r, err := q.CreateReminder(ctx, db.CreateReminderParams{
				UserID: userID, Kind: "custom", LocalTime: ToPgTime(LocalTime{Hour: 15}),
				DaysMask: int16(EveryDay), Tz: "Europe/Moscow", NextFireAt: fire,
			})
			if err != nil {
				t.Fatal(err)
			}

			now := fire.Add(30 * time.Second)
			s := &fakeSender{onSend: tt.onSend}
			w := &Worker{Pool: pool, Sender: s, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), BatchSize: 100, Now: func() time.Time { return now }}

			for range 2 {
				if err := w.Tick(ctx); err != nil {
					t.Fatal(err)
				}

				now = now.Add(tt.later)
			}

			var status string
			if err := pool.QueryRow(ctx, "SELECT status FROM reminder_sends WHERE reminder_id = $1 AND fire_at = $2", r.ID, fire).Scan(&status); err != nil {
				t.Fatal(err)
			}

			if s.calls != tt.calls || status != tt.wantStatus {
				t.Fatalf("%d calls, status %s; want %d, %s", s.calls, status, tt.calls, tt.wantStatus)
			}
		})
	}

	// Процесс остановился после отметки sending: сообщение могло уйти, повтора нет.
	if _, err := pool.Exec(ctx, "UPDATE reminder_sends SET status = 'sending' WHERE user_id = $1", userID); err != nil {
		t.Fatal(err)
	}

	s := &fakeSender{}
	w := &Worker{Pool: pool, Sender: s, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), BatchSize: 100, Now: func() time.Time { return fire.Add(time.Minute) }}

	if err := w.Tick(ctx); err != nil || s.calls != 0 {
		t.Fatalf("interrupted send repeated: %d calls, err %v", s.calls, err)
	}

	// Через месяц журнал пуст, а приступ, открытый больше 72 часов, — с неизвестным концом.
	if _, err := pool.Exec(ctx, `INSERT INTO attacks (user_id, started_at, tz, local_date, intensity)
		VALUES ($1, $2, 'Europe/Moscow', '2026-11-29', 6)`, userID, fire); err != nil {
		t.Fatal(err)
	}

	w.Now = func() time.Time { return fire.AddDate(0, 0, 31) }
	if err := w.housekeep(ctx); err != nil {
		t.Fatal(err)
	}

	var sends, open int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM reminder_sends WHERE user_id = $1),
		(SELECT count(*) FROM attacks WHERE user_id = $1 AND NOT end_unknown)`, userID).Scan(&sends, &open); err != nil {
		t.Fatal(err)
	}

	if sends != 0 || open != 0 {
		t.Fatalf("after cleanup: %d sends, %d open attacks", sends, open)
	}
}
