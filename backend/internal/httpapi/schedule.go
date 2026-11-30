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

// upsertRecurring создаёт или обновляет регулярное напоминание пользователя вида kind
// (для профилактики — по medicationID). next_fire_at считается только через NextFireAt.
func upsertRecurring(
	ctx context.Context, q *db.Queries, userID int64, kind string, medicationID *int64,
	lt reminders.LocalTime, mask reminders.DaysMask, tz string, enabled bool, now time.Time,
) error {
	next, err := reminders.NextFireAt(lt, loadLocation(tz), mask, now)
	if err != nil {
		return err
	}

	var existing db.Reminder
	if medicationID != nil {
		existing, err = q.GetMedicationReminder(ctx, db.GetMedicationReminderParams{UserID: userID, MedicationID: medicationID})
	} else {
		existing, err = q.GetUserReminder(ctx, db.GetUserReminderParams{UserID: userID, Kind: kind})
	}

	switch {
	case errors.Is(err, pgx.ErrNoRows):
		rem, err := q.CreateReminder(ctx, db.CreateReminderParams{
			UserID: userID, Kind: kind, LocalTime: reminders.ToPgTime(lt), DaysMask: int16(mask),
			Tz: tz, MedicationID: medicationID, NextFireAt: next,
		})
		if err != nil || enabled {
			return err
		}

		_, err = q.UpdateReminderSchedule(ctx, db.UpdateReminderScheduleParams{
			ID: rem.ID, LocalTime: rem.LocalTime, DaysMask: rem.DaysMask, Tz: tz, NextFireAt: next, Enabled: false,
		})

		return err
	case err != nil:
		return err
	}

	_, err = q.UpdateReminderSchedule(ctx, db.UpdateReminderScheduleParams{
		ID: existing.ID, LocalTime: reminders.ToPgTime(lt), DaysMask: int16(mask), Tz: tz,
		NextFireAt: next, Enabled: enabled,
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

	loc := loadLocation(tz)

	for _, rem := range list {
		lt, err := reminders.FromPgTime(rem.LocalTime)
		if err != nil {
			continue
		}

		mask, err := reminders.DaysMaskFromDB(rem.DaysMask)
		if err != nil {
			continue
		}

		next, err := reminders.NextFireAt(lt, loc, mask, now)
		if err != nil {
			continue
		}

		if err := q.RetimeReminder(ctx, db.RetimeReminderParams{ID: rem.ID, Tz: tz, NextFireAt: next}); err != nil {
			return err
		}
	}

	return nil
}
