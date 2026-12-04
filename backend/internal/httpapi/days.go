package httpapi

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// pathDate разбирает {date} из пути; 422 при мусоре.
func pathDate(w http.ResponseWriter, r *http.Request) (time.Time, bool) {
	d, err := time.Parse(time.DateOnly, chi.URLParam(r, "date"))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "bad date")
		return time.Time{}, false
	}

	return d, true
}

// pastPathDate — {date} из пути, не позже сегодняшнего дня по часам пользователя; иначе 422.
func (s *Server) pastPathDate(w http.ResponseWriter, r *http.Request) (int64, time.Time, bool) {
	day, ok := pathDate(w, r)
	if !ok {
		return 0, time.Time{}, false
	}

	u, err := s.user(r.Context())
	if err != nil {
		s.fail(w, r, "get user", err)
		return 0, time.Time{}, false
	}

	if day.After(diary.LocalDate(s.Now(), loadLocation(u.Tz))) {
		writeError(w, http.StatusUnprocessableEntity, "date in the future")
		return 0, time.Time{}, false
	}

	return u.ID, day, true
}

// putPainFree отмечает день без боли («Не болело» в календаре). Повтор ничего не меняет,
// день с приступом — 409.
func (s *Server) putPainFree(w http.ResponseWriter, r *http.Request) {
	uid, day, ok := s.pastPathDate(w, r)
	if !ok {
		return
	}

	n, err := db.New(s.Pool).MarkPainFree(r.Context(), db.MarkPainFreeParams{UserID: uid, LocalDate: day})
	if err != nil {
		s.fail(w, r, "mark pain free", err)
		return
	}

	if n == 0 {
		writeError(w, http.StatusConflict, "day has an attack")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// deletePainFree снимает отметку «без боли»; снять несуществующую — не ошибка.
func (s *Server) deletePainFree(w http.ResponseWriter, r *http.Request) {
	day, ok := pathDate(w, r)
	if !ok {
		return
	}

	ctx := r.Context()
	if err := db.New(s.Pool).UnmarkPainFree(ctx, db.UnmarkPainFreeParams{UserID: userID(ctx), LocalDate: day}); err != nil {
		s.fail(w, r, "unmark pain free", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
