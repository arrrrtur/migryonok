package httpapi

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/arrrrtur/migryonok/backend/internal/reminders"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// Виды регулярных напоминаний.
const (
	kindDailyCheckin  = "daily_checkin"
	kindWeeklySummary = "weekly_summary"
	kindPreventive    = "preventive_med"
	kindMedFollowup   = "med_followup"
	kindRestCheck     = "rest_check"
)

// Расписание по умолчанию.
var (
	defaultCheckin = reminders.LocalTime{Hour: 21}
	weeklyTime     = reminders.LocalTime{Hour: 20}
)

const sundayOnly = reminders.DaysMask(1 << 6)

// doseSchedule — режим «раз в N дней»: интервал, дата прошлого и ближайшего приёма.
type doseSchedule struct {
	Interval int16
	LastDose *time.Time
	Due      time.Time
}

// upsertRecurring создаёт или обновляет регулярное напоминание пользователя вида kind
// по маске дней.
func upsertRecurring(
	ctx context.Context, q *db.Queries, userID int64, kind string,
	lt reminders.LocalTime, mask reminders.DaysMask, tz string, enabled bool, now time.Time,
) error {
	return upsertReminder(ctx, q, db.Reminder{
		UserID: userID, Kind: kind, LocalTime: reminders.ToPgTime(lt),
		DaysMask: int16(mask), Tz: tz, Enabled: enabled,
	}, nil, now)
}

// upsertReminder создаёт или обновляет регулярное напоминание по образцу want; dose != nil —
// режим «раз в N дней». next_fire_at считается только через reminders.NextFor.
func upsertReminder(ctx context.Context, q *db.Queries, want db.Reminder, dose *doseSchedule, now time.Time) error {
	if dose != nil {
		want.IntervalDays, want.LastDoseOn, want.DueOn = &dose.Interval, dose.LastDose, &dose.Due
	}

	next, err := reminders.NextFor(want, now)
	if err != nil {
		return err
	}

	var existing db.Reminder
	if want.MedicationID != nil {
		existing, err = q.GetMedicationReminder(ctx, db.GetMedicationReminderParams{UserID: want.UserID, MedicationID: want.MedicationID})
	} else {
		existing, err = q.GetUserReminder(ctx, db.GetUserReminderParams{UserID: want.UserID, Kind: want.Kind})
	}

	switch {
	case errors.Is(err, pgx.ErrNoRows):
		rem, err := q.CreateReminder(ctx, db.CreateReminderParams{
			UserID: want.UserID, Kind: want.Kind, LocalTime: want.LocalTime, DaysMask: want.DaysMask,
			Tz: want.Tz, MedicationID: want.MedicationID, NextFireAt: next,
			IntervalDays: want.IntervalDays, LastDoseOn: want.LastDoseOn, DueOn: want.DueOn,
		})
		if err != nil || want.Enabled {
			return err
		}

		existing = rem
	case err != nil:
		return err
	}

	_, err = q.UpdateReminderSchedule(ctx, db.UpdateReminderScheduleParams{
		ID: existing.ID, LocalTime: want.LocalTime, DaysMask: want.DaysMask, Tz: want.Tz,
		NextFireAt: next, Enabled: want.Enabled,
		IntervalDays: want.IntervalDays, LastDoseOn: want.LastDoseOn, DueOn: want.DueOn,
	})

	return err
}

// setTimezone меняет таймзону и пересчитывает регулярные напоминания с сохранением
// времени «на часах».
func setTimezone(ctx context.Context, q *db.Queries, userID int64, tz string, now time.Time) error {
	if err := q.SetUserTimezone(ctx, db.SetUserTimezoneParams{ID: userID, Tz: tz}); err != nil {
		return err
	}

	list, err := q.ListUserRecurringReminders(ctx, userID)
	if err != nil {
		return err
	}

	for _, rem := range list {
		rem.Tz = tz

		next, err := reminders.NextFor(rem, now)
		if err != nil {
			continue
		}

		if err := q.RetimeReminder(ctx, db.RetimeReminderParams{ID: rem.ID, Tz: tz, NextFireAt: next}); err != nil {
			return err
		}
	}

	return nil
}
