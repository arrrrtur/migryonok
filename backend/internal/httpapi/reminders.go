package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/arrrrtur/migryonok/backend/internal/reminders"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

type dailyJSON struct {
	Enabled   bool   `json:"enabled"`
	LocalTime string `json:"local_time"`
	DaysMask  int16  `json:"days_mask"`
}

type toggleJSON struct {
	Enabled bool `json:"enabled"`
}

type remindersJSON struct {
	Tz            string     `json:"tz"`
	DailyCheckin  dailyJSON  `json:"daily_checkin"`
	WeeklySummary toggleJSON `json:"weekly_summary"`
	MedFollowup   toggleJSON `json:"med_followup"`
	Pressure      toggleJSON `json:"pressure"`
	// CheckinFactors — вопросы о сне и стрессе после «Не болит» в вечернем чек-ине.
	CheckinFactors toggleJSON `json:"checkin_factors"`
	// NextCheckinAt — ближайшая отправка вопроса в UTC; nil, если выключен.
	NextCheckinAt *time.Time `json:"next_checkin_at"`
}

type remindersPatch struct {
	DailyCheckin *struct {
		Enabled   *bool   `json:"enabled"`
		LocalTime *string `json:"local_time"`
		DaysMask  *int16  `json:"days_mask"`
	} `json:"daily_checkin"`
	WeeklySummary  *toggleJSON `json:"weekly_summary"`
	MedFollowup    *toggleJSON `json:"med_followup"`
	Pressure       *toggleJSON `json:"pressure"`
	CheckinFactors *toggleJSON `json:"checkin_factors"`
}

// recurring — регулярное напоминание вида kind или значения по умолчанию, если строки нет.
func recurring(r *http.Request, q *db.Queries, userID int64, kind string, def reminders.LocalTime, mask reminders.DaysMask) (db.Reminder, bool, error) {
	rem, err := q.GetUserReminder(r.Context(), db.GetUserReminderParams{UserID: userID, Kind: kind})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.Reminder{Kind: kind, LocalTime: reminders.ToPgTime(def), DaysMask: int16(mask)}, false, nil
	}

	return rem, err == nil, err
}

func (s *Server) remindersState(r *http.Request, q *db.Queries) (remindersJSON, error) {
	ctx := r.Context()

	u, err := q.GetUser(ctx, userID(ctx))
	if err != nil {
		return remindersJSON{}, err
	}

	daily, found, err := recurring(r, q, u.ID, kindDailyCheckin, defaultCheckin, reminders.EveryDay)
	if err != nil {
		return remindersJSON{}, err
	}

	weekly, weeklyFound, err := recurring(r, q, u.ID, kindWeeklySummary, weeklyTime, sundayOnly)
	if err != nil {
		return remindersJSON{}, err
	}

	lt, _ := reminders.FromPgTime(daily.LocalTime)
	out := remindersJSON{
		Tz:             u.Tz,
		DailyCheckin:   dailyJSON{Enabled: found && daily.Enabled, LocalTime: lt.String(), DaysMask: daily.DaysMask},
		WeeklySummary:  toggleJSON{Enabled: weeklyFound && weekly.Enabled},
		MedFollowup:    toggleJSON{Enabled: u.NotifyMedFollowup},
		Pressure:       toggleJSON{Enabled: u.NotifyPressure},
		CheckinFactors: toggleJSON{Enabled: u.NotifyCheckinFactors},
	}

	if out.DailyCheckin.Enabled {
		out.NextCheckinAt = &daily.NextFireAt
	}

	return out, nil
}

func (s *Server) getReminders(w http.ResponseWriter, r *http.Request) {
	out, err := s.remindersState(r, db.New(s.Pool))
	if err != nil {
		s.fail(w, r, "reminders", err)
		return
	}

	writeJSON(w, http.StatusOK, out)
}

// patchReminders меняет расписание и флаги; next_fire_at пересчитывается сразу.
func (s *Server) patchReminders(w http.ResponseWriter, r *http.Request) {
	var in remindersPatch
	if !decode(w, r, &in) {
		return
	}

	ctx := r.Context()
	now := s.Now()

	var out remindersJSON

	err := s.inTx(ctx, func(q *db.Queries) error {
		u, err := q.GetUser(ctx, userID(ctx))
		if err != nil {
			return err
		}

		if p := in.DailyCheckin; p != nil {
			cur, found, err := recurring(r, q, u.ID, kindDailyCheckin, defaultCheckin, reminders.EveryDay)
			if err != nil {
				return err
			}

			lt, _ := reminders.FromPgTime(cur.LocalTime)
			if p.LocalTime != nil {
				if lt, err = reminders.ParseLocalTime(*p.LocalTime); err != nil {
					return badInput{"bad local_time"}
				}
			}

			mask, err := reminders.DaysMaskFromDB(or(p.DaysMask, cur.DaysMask))
			if err != nil || mask == 0 {
				return badInput{"days_mask must select at least one day"}
			}

			enabled := or(p.Enabled, found && cur.Enabled)
			if err := upsertRecurring(ctx, q, u.ID, kindDailyCheckin, nil, lt, mask, u.Tz, enabled, now); err != nil {
				return err
			}
		}

		if in.WeeklySummary != nil {
			if err := upsertRecurring(ctx, q, u.ID, kindWeeklySummary, nil, weeklyTime, sundayOnly, u.Tz, in.WeeklySummary.Enabled, now); err != nil {
				return err
			}
		}

		if in.MedFollowup != nil || in.Pressure != nil {
			med, pressure := u.NotifyMedFollowup, u.NotifyPressure
			if in.MedFollowup != nil {
				med = in.MedFollowup.Enabled
			}

			if in.Pressure != nil {
				pressure = in.Pressure.Enabled
			}

			if err := q.SetUserNotify(ctx, db.SetUserNotifyParams{ID: u.ID, NotifyMedFollowup: med, NotifyPressure: pressure}); err != nil {
				return err
			}
		}

		if in.CheckinFactors != nil {
			err := q.SetUserCheckinFactors(ctx, db.SetUserCheckinFactorsParams{ID: u.ID, NotifyCheckinFactors: in.CheckinFactors.Enabled})
			if err != nil {
				return err
			}
		}

		out, err = s.remindersState(r, q)

		return err
	})
	if s.badOrFail(w, r, "update reminders", err) {
		return
	}

	writeJSON(w, http.StatusOK, out)
}
