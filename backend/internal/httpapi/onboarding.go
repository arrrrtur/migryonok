package httpapi

import (
	"net/http"

	"github.com/arrrrtur/migryonok/backend/internal/reminders"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

type onboardingInput struct {
	Tz          string            `json:"tz"`
	CheckinTime string            `json:"checkin_time"`
	WriteAccess bool              `json:"write_access"`
	Medications []medicationInput `json:"medications"`
	// ConsentVersion — версия текста, с которым согласился человек; нет — приложение открыли до его появления.
	ConsentVersion *int16 `json:"consent_version"`
}

const maxOnboardingMeds = 20

// postOnboarding сохраняет онбординг одной транзакцией: таймзона, аптечка, ежедневный
// вопрос и итоги недели, onboarded = true. Повторный вызов не плодит напоминания.
func (s *Server) postOnboarding(w http.ResponseWriter, r *http.Request) {
	var in onboardingInput
	if !decode(w, r, &in) {
		return
	}

	tz, ok := validTZ(in.Tz)
	if !ok {
		writeError(w, http.StatusUnprocessableEntity, "unknown timezone")
		return
	}

	lt := defaultCheckin

	if in.CheckinTime != "" {
		var err error
		if lt, err = reminders.ParseLocalTime(in.CheckinTime); err != nil {
			writeError(w, http.StatusUnprocessableEntity, "bad checkin_time")
			return
		}
	}

	if in.ConsentVersion != nil && !validConsent(*in.ConsentVersion) {
		writeError(w, http.StatusUnprocessableEntity, badConsent)
		return
	}

	if len(in.Medications) > maxOnboardingMeds {
		writeError(w, http.StatusUnprocessableEntity, "too many medications")
		return
	}

	for _, m := range in.Medications {
		if msg := m.validate(true); msg != "" {
			writeError(w, http.StatusUnprocessableEntity, msg)
			return
		}
	}

	ctx := r.Context()
	uid := userID(ctx)
	now := s.Now()

	var u db.User

	err := s.inTx(ctx, func(q *db.Queries) error {
		if err := setTimezone(ctx, q, uid, tz, now); err != nil {
			return err
		}

		if err := q.SetUserWriteAccess(ctx, db.SetUserWriteAccessParams{ID: uid, WriteAccess: in.WriteAccess}); err != nil {
			return err
		}

		if in.ConsentVersion != nil {
			if err := q.SetUserConsent(ctx, db.SetUserConsentParams{ID: uid, Version: *in.ConsentVersion, At: now}); err != nil {
				return err
			}
		}

		for _, m := range in.Medications {
			if _, err := createMedication(ctx, q, uid, m); err != nil {
				return err
			}
		}

		// Без разрешения писать напоминания создаются выключенными: включить можно в настройках.
		if err := upsertRecurring(ctx, q, uid, kindDailyCheckin, lt, reminders.EveryDay, tz, in.WriteAccess, now); err != nil {
			return err
		}

		if err := upsertRecurring(ctx, q, uid, kindWeeklySummary, weeklyTime, sundayOnly, tz, in.WriteAccess, now); err != nil {
			return err
		}

		if err := q.SetUserOnboarded(ctx, uid); err != nil {
			return err
		}

		var err error

		u, err = q.GetUser(ctx, uid)

		return err
	})
	if err != nil {
		s.fail(w, r, "onboarding", err)
		return
	}

	deviceTZ, _ := validTZ(r.Header.Get(TimezoneHeader))
	writeJSON(w, http.StatusOK, toMe(u, deviceTZ))
}
