package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/arrrrtur/migryonok/backend/internal/reminders"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

type meResponse struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	Tz        string `json:"tz"`
	Onboarded bool   `json:"onboarded"`
	// DeviceTz отличается от Tz — фронт спрашивает «Похоже, вы в другом
	// часовом поясе. Присылать напоминания по местному времени?».
	DeviceTz   string `json:"device_tz,omitempty"`
	TzMismatch bool   `json:"tz_mismatch"`
}

// validTZ возвращает зону, если это корректное IANA-имя.
func validTZ(name string) (string, bool) {
	if name == "" || name == "Local" {
		return "", false
	}

	if _, err := time.LoadLocation(name); err != nil {
		return "", false
	}

	return name, true
}

// getMe вызывается при каждом открытии Mini App: создаёт или обновляет
// пользователя. Новому пользователю таймзона берётся с устройства.
func (s *Server) getMe(w http.ResponseWriter, r *http.Request) {
	tg := InitData(r.Context()).User
	deviceTZ, ok := validTZ(r.Header.Get(TimezoneHeader))

	initialTZ := deviceTZ
	if !ok {
		initialTZ = "UTC"
	}

	locale := tg.LanguageCode
	if locale == "" {
		locale = "ru"
	}

	u, err := db.New(s.Pool).UpsertUser(r.Context(), db.UpsertUserParams{
		ID:        tg.ID,
		FirstName: tg.FirstName,
		Username:  pgtype.Text{String: tg.Username, Valid: tg.Username != ""},
		Locale:    locale,
		Tz:        initialTZ,
	})
	if err != nil {
		s.Log.Error("upsert user", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")

		return
	}

	writeJSON(w, http.StatusOK, meResponse{
		ID:         u.ID,
		FirstName:  u.FirstName,
		Tz:         u.Tz,
		Onboarded:  u.Onboarded,
		DeviceTz:   deviceTZ,
		TzMismatch: ok && deviceTZ != u.Tz,
	})
}

// putTimezone меняет таймзону пользователя и пересчитывает next_fire_at
// всех его регулярных напоминаний: локальное время «на часах» сохраняется.
func (s *Server) putTimezone(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tz string `json:"tz"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "bad json")
		return
	}

	tz, ok := validTZ(body.Tz)
	if !ok {
		writeError(w, http.StatusUnprocessableEntity, "unknown timezone")
		return
	}

	loc, _ := time.LoadLocation(tz)
	userID := InitData(r.Context()).User.ID
	now := s.Now()

	ctx := r.Context()

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	defer tx.Rollback(ctx) //nolint:errcheck // после Commit вернёт ErrTxClosed, это нормально

	q := db.New(tx)

	if err := q.SetUserTimezone(ctx, db.SetUserTimezoneParams{ID: userID, Tz: tz}); err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	list, err := q.ListUserRecurringReminders(ctx, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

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
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
	}

	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
