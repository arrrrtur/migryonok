// Package journal — запись приступов и приёмов лекарств. API и бот пишут в дневник только через него,
// чтобы правила были одни: не больше одного идущего приступа, единый расчёт конца и дней боли,
// повтор запроса или нажатия не создаёт вторую строку. Функции вызываются внутри транзакции.
package journal

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// ErrUnknownMedication — лекарства нет в аптечке пользователя.
var ErrUnknownMedication = errors.New("journal: unknown medication")

// Location — зона по имени IANA; неизвестная — UTC.
func Location(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}

	return loc
}

// End — конец приступа и всё, что из него следует: чип длительности и последний день боли.
type End struct {
	diary.End

	Bucket   *string
	LastDate *time.Time
}

// NewEnd сводит конец приступа. У известного конца чип считается по длительности; если с последней
// отметки seen прошло больше diary.ActiveWindow, приступ забыли закрыть — его конец неизвестен.
func NewEnd(started, seen time.Time, e diary.End, chosen *string, now time.Time, loc *time.Location) End {
	if e.Ongoing() && now.Sub(seen) > diary.ActiveWindow {
		e.Unknown = true
	}

	out := End{End: e}

	switch {
	case e.At != nil && !e.Unknown:
		out.Bucket = new(diary.BucketFor(started, *e.At, chosen))
	case e.Ongoing():
		out.Bucket = new(diary.BucketOngoing)
	case chosen != nil && *chosen != diary.BucketOngoing:
		out.Bucket = chosen
	}

	out.LastDate = diary.LastDate(started, e, loc)

	return out
}

// ChipEnd — конец по чипу длительности, когда время конца не указано. Чип пользователя сохраняется,
// даже если приступ обрезан текущим моментом.
func ChipEnd(started, seen time.Time, bucket *string, now time.Time, loc *time.Location) End {
	out := NewEnd(started, seen, diary.EndFor(bucket, started, now, loc), bucket, now, loc)
	if out.At != nil {
		out.Bucket = bucket
	}

	return out
}

// Start записывает приступ. Повтор с тем же ClientID возвращает уже созданный (existed = true).
// Новый идущий приступ вытесняет прежний; запись, начатая раньше идущего приступа, сама получает
// «конец неизвестен».
func Start(ctx context.Context, q *db.Queries, p db.CreateAttackParams) (a db.Attack, existed bool, err error) {
	if err := q.LockUser(ctx, p.UserID); err != nil {
		return a, false, err
	}

	if p.ClientID.Valid {
		a, err = q.GetAttackByClientID(ctx, db.GetAttackByClientIDParams{UserID: p.UserID, ClientID: p.ClientID})
		if err == nil || !errors.Is(err, pgx.ErrNoRows) {
			return a, err == nil, err
		}
	}

	if p.EndedAt == nil && !p.EndUnknown {
		later, err := q.HasLaterOngoing(ctx, db.HasLaterOngoingParams{UserID: p.UserID, StartedAt: p.StartedAt})
		if err != nil {
			return a, false, err
		}

		if later {
			p.EndUnknown, p.DurationBucket, p.LastDate = true, nil, &p.LocalDate
		} else if err := q.ReleaseOngoing(ctx, p.UserID); err != nil {
			return a, false, err
		}
	}

	if a, err = q.CreateAttack(ctx, p); err != nil {
		return a, false, err
	}

	_, err = q.CreateReading(ctx, db.CreateReadingParams{
		AttackID: a.ID, At: a.StartedAt, LocalDate: a.LocalDate, Intensity: a.Intensity,
	})

	return a, false, err
}

// ErrOutsideAttack — момент замера раньше начала или позже конца приступа.
var ErrOutsideAttack = errors.New("journal: reading outside the attack")

// readingWindow — замер раньше этого срока после прошлого исправляет его, а не добавляет новый.
const readingWindow = 5 * time.Minute

// Measure записывает силу боли в момент at и пересчитывает силу приступа. Повтор с тем же clientID
// ничего не меняет.
func Measure(ctx context.Context, q *db.Queries, a db.Attack, at time.Time, intensity int16, clientID pgtype.UUID) error {
	if at.Before(a.StartedAt) || a.EndedAt != nil && !a.EndUnknown && at.After(*a.EndedAt) {
		return ErrOutsideAttack
	}

	if clientID.Valid {
		known, err := q.ReadingExists(ctx, db.ReadingExistsParams{AttackID: a.ID, ClientID: clientID})
		if err != nil || known {
			return err
		}
	}

	last, err := q.LastReadingBefore(ctx, db.LastReadingBeforeParams{AttackID: a.ID, At: at})

	switch {
	case err == nil && at.Sub(last.At) < readingWindow:
		err = q.ReplaceReading(ctx, db.ReplaceReadingParams{ID: last.ID, Intensity: intensity, ClientID: clientID})
	case err == nil || errors.Is(err, pgx.ErrNoRows):
		_, err = q.CreateReading(ctx, db.CreateReadingParams{
			AttackID: a.ID, At: at, LocalDate: diary.LocalDate(at, Location(a.Tz)), Intensity: intensity, ClientID: clientID,
		})
	}

	if err != nil {
		return err
	}

	if err := q.TouchAttack(ctx, db.TouchAttackParams{ID: a.ID, At: at}); err != nil {
		return err
	}

	return refresh(ctx, q, a.ID)
}

// Update сохраняет правку приступа cur. Вместе с началом двигается первый замер, новая сила становится
// максимумом замеров.
func Update(ctx context.Context, q *db.Queries, cur db.Attack, p db.UpdateAttackParams) error {
	a, err := q.UpdateAttack(ctx, p)
	if err != nil {
		return err
	}

	if !a.StartedAt.Equal(cur.StartedAt) {
		err := q.MoveFirstReading(ctx, db.MoveFirstReadingParams{
			AttackID: a.ID, OldStart: cur.StartedAt, NewStart: a.StartedAt, LocalDate: a.LocalDate,
		})
		if err != nil {
			return err
		}
	}

	if a.Intensity != cur.Intensity {
		if err := q.SetPeak(ctx, db.SetPeakParams{AttackID: a.ID, Prev: cur.Intensity, Peak: a.Intensity}); err != nil {
			return err
		}
	}

	return refresh(ctx, q, a.ID)
}

// refresh пересчитывает то, что зависит от замеров: силу приступа и последний день, если конец неизвестен.
func refresh(ctx context.Context, q *db.Queries, id int64) error {
	if err := q.RefreshPeak(ctx, id); err != nil {
		return err
	}

	return q.RefreshUnknownSpan(ctx, id)
}

// Seen — последняя отметка, что приступ идёт.
func Seen(a db.Attack) time.Time {
	if a.SeenAt != nil {
		return *a.SeenAt
	}

	return a.StartedAt
}

// Finish закрывает идущий приступ моментом at. false — приступ уже закончен, ничего не изменилось.
func Finish(ctx context.Context, q *db.Queries, a db.Attack, at time.Time) (bool, error) {
	if at.Before(a.StartedAt) {
		at = a.StartedAt
	}

	e := NewEnd(a.StartedAt, a.StartedAt, diary.End{At: &at}, nil, at, Location(a.Tz))

	n, err := q.EndAttackIfOngoing(ctx, db.EndAttackIfOngoingParams{
		ID: a.ID, UserID: a.UserID, EndedAt: e.At, DurationBucket: e.Bucket, LastDate: e.LastDate,
	})
	if err != nil || n == 0 {
		return false, err
	}

	return true, q.RefreshPeak(ctx, a.ID)
}

// Over — приступ закончился или его конец неизвестен.
func Over(a db.Attack) bool { return a.EndedAt != nil || a.EndUnknown }

// Intake — приём лекарства.
type Intake struct {
	MedicationID int64
	AttackID     *int64
	TakenAt      time.Time
	Qty          int16
	// ClientID — ключ записи на клиенте: повтор с ним возвращает прежний приём.
	ClientID pgtype.UUID
	// Tap — нажатие кнопки в чате: такая же строка за тот же день, записанная за последнюю минуту, — это она и есть.
	Tap bool
}

// Take записывает приём в зоне tz. existed — приём уже был записан раньше.
func Take(ctx context.Context, q *db.Queries, userID int64, tz string, in Intake) (i db.MedIntake, existed bool, err error) {
	date := diary.LocalDate(in.TakenAt, Location(tz))

	if in.Tap {
		if err := q.LockUser(ctx, userID); err != nil {
			return i, false, err
		}

		i, err = q.RecentSameIntake(ctx, db.RecentSameIntakeParams{
			UserID: userID, MedicationID: in.MedicationID, AttackID: in.AttackID, LocalDate: date,
		})
		if err == nil || !errors.Is(err, pgx.ErrNoRows) {
			return i, err == nil, err
		}
	}

	i, err = q.CreateIntake(ctx, db.CreateIntakeParams{
		UserID: userID, MedicationID: in.MedicationID, AttackID: in.AttackID, TakenAt: in.TakenAt, Tz: tz,
		LocalDate: date, Qty: in.Qty, ClientID: in.ClientID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		if !in.ClientID.Valid {
			return i, false, ErrUnknownMedication
		}

		i, err = q.GetIntakeByClientID(ctx, db.GetIntakeByClientIDParams{UserID: userID, ClientID: in.ClientID})
		if errors.Is(err, pgx.ErrNoRows) {
			return i, false, ErrUnknownMedication
		}

		return i, err == nil, err
	}

	if err == nil && in.AttackID != nil {
		if err = q.TouchAttack(ctx, db.TouchAttackParams{ID: *in.AttackID, At: in.TakenAt}); err == nil {
			err = q.RefreshUnknownSpan(ctx, *in.AttackID)
		}
	}

	return i, false, err
}
