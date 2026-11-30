package reminders

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// ErrRecipientBlocked возвращает Sender, если пользователь заблокировал бота (403).
var ErrRecipientBlocked = errors.New("reminders: recipient blocked the bot")

// Sender отправляет напоминание пользователю (реализация в пакете bot).
type Sender interface {
	SendReminder(ctx context.Context, r db.Reminder) error
}

// Worker раз в Interval забирает созревшие напоминания и отправляет их.
type Worker struct {
	Pool      *pgxpool.Pool
	Sender    Sender
	Log       *slog.Logger
	Interval  time.Duration
	BatchSize int32
	Now       func() time.Time
}

// Run крутит цикл до отмены ctx.
func (w *Worker) Run(ctx context.Context) error {
	if w.Interval == 0 {
		w.Interval = time.Minute
	}

	if w.BatchSize == 0 {
		w.BatchSize = 100
	}

	if w.Now == nil {
		w.Now = time.Now
	}

	t := time.NewTicker(w.Interval)
	defer t.Stop()

	for {
		if err := w.Tick(ctx); err != nil {
			w.Log.Error("reminders tick", "err", err)
		}

		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

// Tick обрабатывает одну пачку созревших напоминаний.
//
// TODO: при росте нагрузки вынести отправку из транзакции и добавить
// ограничение скорости под лимиты Bot API (~30 сообщений/с).
func (w *Worker) Tick(ctx context.Context) error {
	now := w.Now().UTC()

	tx, err := w.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // после Commit no-op

	q := db.New(tx)

	due, err := q.LockDueReminders(ctx, db.LockDueRemindersParams{Now: now, BatchSize: w.BatchSize})
	if err != nil {
		return fmt.Errorf("lock due: %w", err)
	}

	for _, r := range due {
		var sentAt *time.Time

		if ShouldSend(r.NextFireAt, now) {
			err := w.Sender.SendReminder(ctx, r)
			switch {
			case errors.Is(err, ErrRecipientBlocked):
				if err := q.DisableUserReminders(ctx, r.UserID); err != nil {
					return err
				}

				continue
			case err != nil:
				// Оставляем next_fire_at как есть: попробуем на следующем тике,
				// пока не выйдем за MaxLateness.
				w.Log.Warn("send reminder", "id", r.ID, "err", err)
				continue
			}

			sentAt = &now
		}

		// Разовые напоминания («помогло?», «напомни через час») без времени «на часах»
		// после срабатывания выключаем.
		if !r.LocalTime.Valid {
			if err := q.DisableReminder(ctx, r.ID); err != nil {
				return err
			}

			continue
		}

		next, err := nextAfter(r, now)
		if err != nil {
			w.Log.Error("next fire", "id", r.ID, "err", err)

			if err := q.DisableReminder(ctx, r.ID); err != nil {
				return err
			}

			continue
		}

		if err := q.AdvanceReminder(ctx, db.AdvanceReminderParams{ID: r.ID, NextFireAt: next, LastSentAt: sentAt}); err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		return err
	}

	return nil
}

func nextAfter(r db.Reminder, now time.Time) (time.Time, error) {
	loc, err := time.LoadLocation(r.Tz)
	if err != nil {
		return time.Time{}, err
	}

	lt, err := FromPgTime(r.LocalTime)
	if err != nil {
		return time.Time{}, err
	}

	mask, err := DaysMaskFromDB(r.DaysMask)
	if err != nil {
		return time.Time{}, err
	}

	return NextFireAt(lt, loc, mask, now)
}

// FromPgTime переводит postgres time в LocalTime.
func FromPgTime(t pgtype.Time) (LocalTime, error) {
	if !t.Valid {
		return LocalTime{}, errors.New("reminders: local_time is null")
	}

	mins := t.Microseconds / int64(time.Minute/time.Microsecond)

	return LocalTime{Hour: int(mins / 60), Minute: int(mins % 60)}, nil
}

// ToPgTime переводит LocalTime в postgres time.
func ToPgTime(lt LocalTime) pgtype.Time {
	return pgtype.Time{
		Microseconds: int64(lt.Hour)*int64(time.Hour/time.Microsecond) + int64(lt.Minute)*int64(time.Minute/time.Microsecond),
		Valid:        true,
	}
}
