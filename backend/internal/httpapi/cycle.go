package httpapi

import (
	"context"
	"net/http"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// cycleStarts загружает отметки начала месячных, окна которых задевают период [from, to].
func cycleStarts(ctx context.Context, q *db.Queries, userID int64, from, to diary.Date) ([]diary.Date, error) {
	spanFrom, spanTo := diary.CycleSpan(from, to)
	return q.CycleStarts(ctx, db.CycleStartsParams{UserID: userID, FromDate: spanFrom, ToDate: spanTo})
}

// putCycleStart отмечает день начала месячных. Повторная отметка ничего не меняет;
// дата позже сегодняшней по часам пользователя — 422.
func (s *Server) putCycleStart(w http.ResponseWriter, r *http.Request) {
	uid, day, ok := s.pastPathDate(w, r)
	if !ok {
		return
	}

	if err := db.New(s.Pool).AddCycleStart(r.Context(), db.AddCycleStartParams{UserID: uid, LocalDate: day}); err != nil {
		s.fail(w, r, "add cycle start", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// deleteCycleStart снимает отметку; снять несуществующую — не ошибка.
func (s *Server) deleteCycleStart(w http.ResponseWriter, r *http.Request) {
	day, ok := pathDate(w, r)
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
