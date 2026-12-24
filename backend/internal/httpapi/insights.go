package httpapi

import (
	"net/http"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// insightsJSON — ответ GET /insights: выводы и курсы профилактики.
type insightsJSON struct {
	diary.Insights
	Courses []courseJSON `json:"courses"`
}

// getInsights — экран «Выводы».
func (s *Server) getInsights(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(s.Pool)

	u, err := s.user(ctx)
	if err != nil {
		s.fail(w, r, "get user", err)
		return
	}

	in := diary.StatsInput{Today: diary.LocalDate(s.Now(), loadLocation(u.Tz)), TrackCycle: u.TrackCycle}

	if err = loadStats(ctx, q, u, diary.InsightsFrom(in.Today), &in); err != nil {
		s.fail(w, r, "insights input", err)
		return
	}

	if u.TrackCycle {
		from, to := diary.RecentWindow(in.Today)
		if in.CycleStarts, err = cycleStarts(ctx, q, u.ID, from, to); err != nil {
			s.fail(w, r, "cycle starts", err)
			return
		}
	}

	cs, err := courses(ctx, q, u.ID, in.Today, in.First)
	if err != nil {
		s.fail(w, r, "courses", err)
		return
	}

	writeJSON(w, http.StatusOK, insightsJSON{Insights: diary.ComputeInsights(in), Courses: cs})
}
