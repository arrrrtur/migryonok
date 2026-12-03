package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// maxMidasHistory — сколько последних результатов отдаём экрану.
const maxMidasHistory = 20

type midasJSON struct {
	ID        int64     `json:"id"`
	Answers   []int16   `json:"answers"`
	Score     int16     `json:"score"`
	TakenAt   time.Time `json:"taken_at"`
	LocalDate string    `json:"local_date"`
}

type midasStateJSON struct {
	// Results — история, новые первыми.
	Results []midasJSON `json:"results"`
	// Due — пора предложить опросник: результатов нет или последнему 90+ дней.
	Due bool `json:"due"`
	// Hint — подсказка из дневника за последние 3 месяца.
	Hint struct {
		PainDays int `json:"pain_days"`
		// ImpactDays — из них дней, когда боль мешала делам (отмечено в записи приступа).
		ImpactDays int    `json:"impact_days"`
		From       string `json:"from"`
		To         string `json:"to"`
	} `json:"hint"`
}

func toMidasJSON(m db.MidasResult) midasJSON {
	return midasJSON{ID: m.ID, Answers: m.Answers, Score: m.Score, TakenAt: m.TakenAt, LocalDate: m.LocalDate.Format(time.DateOnly)}
}

func (s *Server) getMidas(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(s.Pool)

	u, err := s.user(ctx)
	if err != nil {
		s.fail(w, r, "get user", err)
		return
	}

	list, err := q.ListMidasResults(ctx, db.ListMidasResultsParams{UserID: u.ID, MaxRows: maxMidasHistory})
	if err != nil {
		s.fail(w, r, "midas", err)
		return
	}

	out := midasStateJSON{Results: []midasJSON{}}
	for _, m := range list {
		out.Results = append(out.Results, toMidasJSON(m))
	}

	today := diary.LocalDate(s.Now(), loadLocation(u.Tz))

	var last *time.Time
	if len(list) > 0 {
		last = &list[0].LocalDate
	}

	out.Due = diary.MIDASDue(last, today)

	cur, _, err := diary.PeriodWindow(today, "3m")
	if err != nil {
		s.fail(w, r, "midas window", err)
		return
	}

	pains, err := q.PainDays(ctx, db.PainDaysParams{UserID: u.ID, FromDate: cur[0], ToDate: cur[1]})
	if err != nil {
		s.fail(w, r, "midas pain days", err)
		return
	}

	logs, err := q.DayLogs(ctx, db.DayLogsParams{UserID: u.ID, FromDate: cur[0], ToDate: cur[1]})
	if err != nil {
		s.fail(w, r, "midas day logs", err)
		return
	}

	var d diary.Days
	for _, p := range pains {
		d.Pains = append(d.Pains, diary.DayPain{Date: p.LocalDate, Intensity: int(p.Intensity)})
	}

	for _, l := range logs {
		d.Logs = append(d.Logs, diary.DayLog{Date: l.LocalDate, HadHeadache: l.HadHeadache})
	}

	impact, err := q.CountImpactDays(ctx, db.CountImpactDaysParams{UserID: u.ID, FromDate: cur[0], ToDate: cur[1]})
	if err != nil {
		s.fail(w, r, "midas impact days", err)
		return
	}

	out.Hint.PainDays = len(d.PainByDay())
	out.Hint.ImpactDays = int(impact)
	out.Hint.From, out.Hint.To = cur[0].Format(time.DateOnly), cur[1].Format(time.DateOnly)

	writeJSON(w, http.StatusOK, out)
}

func (s *Server) postMidas(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Answers []int `json:"answers"`
	}
	if !decode(w, r, &in) {
		return
	}

	score, err := diary.MIDASScore(in.Answers)
	if errors.Is(err, diary.ErrInvalid) {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	ctx := r.Context()

	u, err := s.user(ctx)
	if err != nil {
		s.fail(w, r, "get user", err)
		return
	}

	answers := make([]int16, len(in.Answers))
	for i, a := range in.Answers {
		answers[i] = int16(a) //nolint:gosec // 0..92 проверено в MIDASScore
	}

	now := s.Now().UTC()

	m, err := db.New(s.Pool).CreateMidasResult(ctx, db.CreateMidasResultParams{
		UserID: u.ID, Answers: answers, Score: int16(score), //nolint:gosec // не больше 5×92
		TakenAt: now, Tz: u.Tz, LocalDate: diary.LocalDate(now, loadLocation(u.Tz)),
	})
	if err != nil {
		s.fail(w, r, "create midas", err)
		return
	}

	writeJSON(w, http.StatusCreated, toMidasJSON(m))
}
