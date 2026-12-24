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

	from := prev[0]

	attacks, err := q.StatAttacks(ctx, db.StatAttacksParams{UserID: u.ID, FromDate: from, ToDate: in.Today})
	if err != nil {
		return in, err
	}

	for _, a := range attacks {
		in.Attacks = append(in.Attacks, diary.StatAttack{
			Date: a.FirstDate, Last: a.LastDate, Intensity: int(a.Intensity), Triggers: a.Triggers,
		})
	}

	intakes, err := q.StatIntakes(ctx, db.StatIntakesParams{UserID: u.ID, FromDate: from, ToDate: in.Today})
	if err != nil {
		return in, err
	}

	for _, i := range intakes {
		name := i.Name
		if i.Dose != "" {
			name += " " + i.Dose
		}

		in.Intakes = append(in.Intakes, diary.StatIntake{Date: i.LocalDate, Medication: name, Relief: i.Relief})
	}

	// Подсказке о хронической боли нужны три полных месяца до текущего: берём только недостающие дни,
	// приступ на границе уже учтён выше.
	chronicFrom := diary.MonthStart(in.Today).AddDate(0, -3, 0)
	if chronicFrom.Before(from) {
		more, err := q.PainDays(ctx, db.PainDaysParams{UserID: u.ID, FromDate: chronicFrom, ToDate: from.AddDate(0, 0, -1)})
		if err != nil {
			return in, err
		}

		for _, p := range more {
			if p.LastDate.Before(from) {
				in.Attacks = append(in.Attacks, diary.StatAttack{Date: p.FirstDate, Last: p.LastDate, Intensity: int(p.Intensity)})
			}
		}

		from = chronicFrom
	}

	logs, err := q.DayLogs(ctx, db.DayLogsParams{UserID: u.ID, FromDate: from, ToDate: in.Today})
	if err != nil {
		return in, err
	}

	for _, l := range logs {
		in.Logs = append(in.Logs, diary.DayLog{Date: l.LocalDate, HadHeadache: l.HadHeadache})
	}

	first, err := q.FirstAttackDate(ctx, u.ID)
	if err != nil {
		return in, err
	}

	in.First = diary.LocalDate(u.CreatedAt, loadLocation(u.Tz))
	if first.Before(in.First) {
		in.First = first
	}

	return in, nil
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
