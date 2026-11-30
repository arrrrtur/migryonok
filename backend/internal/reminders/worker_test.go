package reminders

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/storage"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

type fakeSender struct {
	sent []int64
	err  error
}

func (f *fakeSender) SendReminder(_ context.Context, r db.Reminder) error {
	if f.err != nil {
		return f.err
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

	// Пользователь заблокировал бота — все его напоминания выключаются.
	_, _ = pool.Exec(ctx, "UPDATE reminders SET next_fire_at = $1 WHERE user_id = $2", now, userID)

	w.Sender = &fakeSender{err: ErrRecipientBlocked}
	if err := w.Tick(ctx); err != nil {
		t.Fatal(err)
	}

	var enabled int

	_ = pool.QueryRow(ctx, "SELECT count(*) FROM reminders WHERE user_id = $1 AND enabled", userID).Scan(&enabled)
	if enabled != 0 {
		t.Fatalf("%d reminders still enabled after 403", enabled)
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
