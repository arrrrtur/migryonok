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

// NewEnd сводит конец приступа. У известного конца чип считается по длительности; приступ, который
// «идёт» дольше diary.ActiveWindow, забыли закрыть — его конец неизвестен.
func NewEnd(started time.Time, e diary.End, chosen *string, now time.Time, loc *time.Location) End {
	if e.Ongoing() && now.Sub(started) > diary.ActiveWindow {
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
func ChipEnd(started time.Time, bucket *string, now time.Time, loc *time.Location) End {
	out := NewEnd(started, diary.EndFor(bucket, started, now, loc), bucket, now, loc)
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

	a, err = q.CreateAttack(ctx, p)

	return a, false, err
}

// Finish закрывает идущий приступ моментом at. false — приступ уже закончен, ничего не изменилось.
func Finish(ctx context.Context, q *db.Queries, a db.Attack, at time.Time) (bool, error) {
	if at.Before(a.StartedAt) {
		at = a.StartedAt
	}

	e := NewEnd(a.StartedAt, diary.End{At: &at}, nil, at, Location(a.Tz))

	n, err := q.EndAttackIfOngoing(ctx, db.EndAttackIfOngoingParams{
		ID: a.ID, UserID: a.UserID, EndedAt: e.At, DurationBucket: e.Bucket, LastDate: e.LastDate,
	})

	return n > 0, err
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
		err = q.RefreshUnknownSpan(ctx, *in.AttackID)
	}

	return i, false, err
}
