package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// cycleStarts загружает отметки начала месячных, окна которых задевают период [from, to].
func cycleStarts(ctx context.Context, q *db.Queries, userID int64, from, to diary.Date) ([]diary.Date, error) {
	spanFrom, spanTo := diary.CycleSpan(from, to)
	return q.CycleStarts(ctx, db.CycleStartsParams{UserID: userID, FromDate: spanFrom, ToDate: spanTo})
}

// cycleDate разбирает {date} из пути; 422 при мусоре.
func cycleDate(w http.ResponseWriter, r *http.Request) (time.Time, bool) {
	d, err := time.Parse(time.DateOnly, chi.URLParam(r, "date"))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "bad date")
		return time.Time{}, false
	}

	return d, true
}

// putCycleStart отмечает день начала месячных. Повторная отметка ничего не меняет;
// дата позже сегодняшней по часам пользователя — 422.
func (s *Server) putCycleStart(w http.ResponseWriter, r *http.Request) {
	day, ok := cycleDate(w, r)
	if !ok {
		return
	}

	ctx := r.Context()

	u, err := s.user(ctx)
	if err != nil {
		s.fail(w, r, "get user", err)
		return
	}

	if day.After(diary.LocalDate(s.Now(), loadLocation(u.Tz))) {
		writeError(w, http.StatusUnprocessableEntity, "date in the future")
		return
	}

	if err := db.New(s.Pool).AddCycleStart(ctx, db.AddCycleStartParams{UserID: u.ID, LocalDate: day}); err != nil {
		s.fail(w, r, "add cycle start", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// deleteCycleStart снимает отметку; снять несуществующую — не ошибка.
func (s *Server) deleteCycleStart(w http.ResponseWriter, r *http.Request) {
	day, ok := cycleDate(w, r)
	if !ok {
		return
	}

	ctx := r.Context()
	if err := db.New(s.Pool).DeleteCycleStart(ctx, db.DeleteCycleStartParams{UserID: userID(ctx), LocalDate: day}); err != nil {
		s.fail(w, r, "delete cycle start", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
