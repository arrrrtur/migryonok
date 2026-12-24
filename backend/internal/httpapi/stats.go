package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// statsInput собирает данные текущего и прошлого периода.
func (s *Server) statsInput(ctx context.Context, q *db.Queries, u db.User, period string) (diary.StatsInput, error) {
	in := diary.StatsInput{Today: diary.LocalDate(s.Now(), loadLocation(u.Tz))}

	cur, prev, err := diary.PeriodWindow(in.Today, period)
	if err != nil {
		return in, err
	}

	if u.TrackCycle {
		in.TrackCycle = true
		if in.CycleStarts, err = cycleStarts(ctx, q, u.ID, cur[0], cur[1]); err != nil {
			return in, err
		}
	}

	// Подсказке о хронической боли нужны три полных месяца до текущего.
	from := minDate(prev[0], diary.MonthStart(in.Today).AddDate(0, -3, 0))

	err = loadStats(ctx, q, u, from, &in)

	return in, err
}

// loadStats загружает приступы, приёмы и ответы с даты from по сегодня и начало дневника.
func loadStats(ctx context.Context, q *db.Queries, u db.User, from time.Time, in *diary.StatsInput) error {
	attacks, err := q.StatAttacks(ctx, db.StatAttacksParams{UserID: u.ID, FromDate: from, ToDate: in.Today})
	if err != nil {
		return err
	}

	for _, a := range attacks {
		x := diary.StatAttack{
			Date: a.FirstDate, Last: a.LastDate, Intensity: int(a.Intensity), Triggers: a.Triggers, Hour: int(a.StartHour),
		}

		if a.EndedAt != nil {
			d := a.EndedAt.Sub(a.StartedAt)
			x.Duration = &d
		}

		in.Attacks = append(in.Attacks, x)
	}

	intakes, err := q.StatIntakes(ctx, db.StatIntakesParams{UserID: u.ID, FromDate: from, ToDate: in.Today})
	if err != nil {
		return err
	}

	for _, i := range intakes {
		name := i.Name
		if i.Dose != "" {
			name += " " + i.Dose
		}

		in.Intakes = append(in.Intakes, diary.StatIntake{Date: i.LocalDate, Medication: name, Relief: i.Relief, Kind: i.Kind})
	}

	logs, err := q.DayLogs(ctx, db.DayLogsParams{UserID: u.ID, FromDate: from, ToDate: in.Today})
	if err != nil {
		return err
	}

	for _, l := range logs {
		in.Logs = append(in.Logs, diary.DayLog{Date: l.LocalDate, HadHeadache: l.HadHeadache})
	}

	in.First, err = firstDate(ctx, q, u)

	return err
}

// firstDate — начало дневника: регистрация или самая ранняя запись.
func firstDate(ctx context.Context, q *db.Queries, u db.User) (time.Time, error) {
	first, err := q.FirstAttackDate(ctx, u.ID)
	if err != nil {
		return first, err
	}

	return minDate(first, diary.LocalDate(u.CreatedAt, loadLocation(u.Tz))), nil
}

func (s *Server) getStats(w http.ResponseWriter, r *http.Request) {
	period := r.URL.Query().Get("period")
	ctx := r.Context()

	u, err := s.user(ctx)
	if err != nil {
		s.fail(w, r, "get user", err)
		return
	}

	in, err := s.statsInput(ctx, db.New(s.Pool), u, period)
	if errors.Is(err, diary.ErrPeriod) {
		writeError(w, http.StatusUnprocessableEntity, "period must be 1m, 3m or 1y")
		return
	}

	if err != nil {
		s.fail(w, r, "stats input", err)
		return
	}

	st, err := diary.ComputeStats(in, period)
	if err != nil {
		s.fail(w, r, "stats", err)
		return
	}

	cs, err := courses(ctx, db.New(s.Pool), u.ID, in.Today, in.First)
	if err != nil {
		s.fail(w, r, "courses", err)
		return
	}

	writeJSON(w, http.StatusOK, statsJSON{Stats: st, Courses: cs})
}

// dateOnly — дата без времени из строки YYYY-MM-DD.
func dateOnly(s string) time.Time {
	t, _ := time.Parse(time.DateOnly, s)
	return t
}
