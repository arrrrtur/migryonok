package reminders

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// ErrRecipientBlocked возвращает Sender, если пользователь заблокировал бота (403).
var ErrRecipientBlocked = errors.New("reminders: recipient blocked the bot")

// ErrNotRelevant — спрашивать больше не о чем (приступ закончился, ответ уже дан): не отправлено.
var ErrNotRelevant = errors.New("reminders: not relevant anymore")

// ErrUncertain — запрос ушёл, но ответа нет: сообщение могло дойти, повторять нельзя.
var ErrUncertain = errors.New("reminders: delivery is uncertain")

// Исходы отправки в reminder_sends (см. миграцию reminder_sends).
const (
	sendPending = "pending"
	sendSent    = "sent"
	sendSkipped = "skipped"
	sendBlocked = "blocked"
	sendFailed  = "failed"
)

const (
	// sendGap — пауза между сообщениями: не больше 25 в секунду при лимите Bot API около 30.
	sendGap = 40 * time.Millisecond
	// keepSends — сколько хранить журнал отправки и сработавшие разовые напоминания.
	keepSends = 30 * 24 * time.Hour
	// housekeepEvery — как часто чистить журнал и искать забытые открытые приступы.
	housekeepEvery = time.Hour
)

// Sender отправляет напоминание пользователю (реализация в пакете bot).
type Sender interface {
	SendReminder(ctx context.Context, r db.Reminder) error
}

// Worker раз в Interval забирает созревшие напоминания в журнал отправки и отправляет их.
type Worker struct {
	Pool      *pgxpool.Pool
	Sender    Sender
	Log       *slog.Logger
	Interval  time.Duration
	BatchSize int32
	Now       func() time.Time

	housekept time.Time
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

		if err := w.housekeep(ctx); err != nil {
			w.Log.Error("reminders housekeeping", "err", err)
		}

		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

// Tick обрабатывает одну пачку. Сначала короткая транзакция записывает срабатывания в журнал и
// переносит расписание, потом сообщения уходят уже без открытой транзакции: перезапуск посреди
// пачки не повторяет отправленное.
func (w *Worker) Tick(ctx context.Context) error {
	if err := w.claim(ctx); err != nil {
		return err
	}

	return w.deliver(ctx)
}

// claim переносит созревшие напоминания в журнал отправки.
func (w *Worker) claim(ctx context.Context) error {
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
		// После простоя старые сообщения не приходят: переносится только расписание.
		if ShouldSend(r.NextFireAt, now) {
			err := q.LogReminderSend(ctx, db.LogReminderSendParams{ReminderID: r.ID, UserID: r.UserID, FireAt: r.NextFireAt})
			if err != nil {
				return fmt.Errorf("log send: %w", err)
			}
		}

		if err := w.reschedule(ctx, q, r, now); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

// reschedule переносит регулярное напоминание на следующий запуск и выключает разовое (без времени
// «на часах»: «помогло?», «напомни через час»).
func (w *Worker) reschedule(ctx context.Context, q *db.Queries, r db.Reminder, now time.Time) error {
	if !r.LocalTime.Valid {
		return q.DisableReminder(ctx, r.ID)
	}

	next, err := NextFor(r, now)
	if err != nil {
		w.Log.Error("next fire", "id", r.ID, "err", err)

		return q.DisableReminder(ctx, r.ID)
	}

	return q.AdvanceReminder(ctx, db.AdvanceReminderParams{ID: r.ID, NextFireAt: next})
}

// deliver отправляет то, что ждёт в журнале, в том числе после перезапуска и временных ошибок.
func (w *Worker) deliver(ctx context.Context) error {
	q := db.New(w.Pool)

	list, err := q.PendingSends(ctx, w.BatchSize)
	if err != nil {
		return fmt.Errorf("pending sends: %w", err)
	}

	for i, s := range list {
		if i > 0 {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(sendGap):
			}
		}

		if err := w.sendOne(ctx, q, s); err != nil {
			return fmt.Errorf("send %d: %w", s.ID, err)
		}
	}

	return nil
}

// sendOne отправляет одно срабатывание. Строка становится sending до обращения к Bot API: если
// процесс остановится посередине, она так и останется и повторно не уйдёт.
func (w *Worker) sendOne(ctx context.Context, q *db.Queries, s db.PendingSendsRow) error {
	r := s.Reminder
	r.NextFireAt = s.FireAt // тексты считают дату от момента срабатывания, а не следующего

	n, err := q.ClaimSend(ctx, s.ID)
	if err != nil || n == 0 {
		return err
	}

	now := w.Now().UTC()

	status := sendFailed

	switch {
	case !ShouldSend(s.FireAt, now):
	case r.LocalTime.Valid && !r.Enabled:
		status = sendSkipped // выключили, пока сообщение ждало
	default:
		status = w.send(ctx, q, r)
	}

	// Исход записывается, даже если процесс уже останавливают: иначе отправленное останется sending.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()

	if status == sendSent {
		if err := q.MarkReminderSent(ctx, db.MarkReminderSentParams{ID: r.ID, SentAt: now}); err != nil {
			return err
		}
	}

	return q.FinishSend(ctx, db.FinishSendParams{ID: s.ID, Status: status})
}

// send обращается к Bot API и возвращает исход.
func (w *Worker) send(ctx context.Context, q *db.Queries, r db.Reminder) string {
	err := w.Sender.SendReminder(ctx, r)

	switch {
	case err == nil:
		return sendSent
	case errors.Is(err, ErrNotRelevant):
		return sendSkipped
	case errors.Is(err, ErrRecipientBlocked):
		if err := q.SetBotBlocked(ctx, db.SetBotBlockedParams{ID: r.UserID, BlockedAt: w.Now().UTC()}); err != nil {
			w.Log.Error("bot blocked", "err", err)
		}

		if err := q.DropUserSends(ctx, r.UserID); err != nil {
			w.Log.Error("drop sends", "err", err)
		}

		return sendBlocked
	case errors.Is(err, ErrUncertain):
		w.Log.Warn("send reminder: no answer, will not retry", "id", r.ID, "err", err)

		return sendFailed
	default:
		// Точно не отправлено: повторим на следующем тике, пока не выйдем за MaxLateness.
		w.Log.Warn("send reminder", "id", r.ID, "err", err)

		return sendPending
	}
}

// housekeep раз в час удаляет старый журнал и сработавшие разовые напоминания, а приступы, открытые
// дольше diary.ActiveWindow, отмечает как «конец неизвестен».
func (w *Worker) housekeep(ctx context.Context) error {
	now := w.Now().UTC()
	if now.Sub(w.housekept) < housekeepEvery {
		return nil
	}

	q := db.New(w.Pool)

	if _, err := q.ExpireOngoing(ctx, now.Add(-diary.ActiveWindow)); err != nil {
		return fmt.Errorf("expire attacks: %w", err)
	}

	if err := q.CleanupReminderSends(ctx, now.Add(-keepSends)); err != nil {
		return fmt.Errorf("cleanup sends: %w", err)
	}

	if err := q.CleanupOneShotReminders(ctx, now.Add(-keepSends)); err != nil {
		return fmt.Errorf("cleanup one-shots: %w", err)
	}

	w.housekept = now

	return nil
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
