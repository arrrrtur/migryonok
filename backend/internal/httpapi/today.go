package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// historyDays — насколько далеко назад смотрим для серии без боли.
const historyDays = 400

type todayResponse struct {
	Streak          int             `json:"streak"`
	BestStreakMonth int             `json:"best_streak_month"`
	Week            []diary.WeekDay `json:"week"`
	PillDays        struct {
		Count int `json:"count"`
		Limit int `json:"limit"`
		// Warning — то же мягкое предупреждение, что в календаре за текущий месяц.
		Warning *diary.PillWarning `json:"warning"`
	} `json:"pill_days"`
	LastAttack   *attackJSON `json:"last_attack"`
	ActiveAttack *attackJSON `json:"active_attack"`
	// Pressure — прогноз давления; источника данных пока нет.
	Pressure *struct{} `json:"pressure"`
}

// loadDays собирает приступы, приёмы и ответы чек-ина за период.
func loadDays(ctx context.Context, q *db.Queries, userID int64, from, to time.Time) (diary.Days, error) {
	var d diary.Days

	pains, err := q.PainDays(ctx, db.PainDaysParams{UserID: userID, FromDate: from, ToDate: to})
	if err != nil {
		return d, err
	}

	for _, p := range pains {
		d.Pains = append(d.Pains, diary.DayPain{Date: p.LocalDate, Intensity: int(p.Intensity)})
	}

	intakes, err := q.IntakeDays(ctx, db.IntakeDaysParams{UserID: userID, FromDate: from, ToDate: to})
	if err != nil {
		return d, err
	}

	for _, i := range intakes {
		d.Intakes = append(d.Intakes, diary.DayIntake{Date: i.LocalDate, Kind: i.Kind})
	}

	logs, err := q.DayLogs(ctx, db.DayLogsParams{UserID: userID, FromDate: from, ToDate: to})
	if err != nil {
		return d, err
	}

	for _, l := range logs {
		d.Logs = append(d.Logs, diary.DayLog{
			Date: l.LocalDate, HadHeadache: l.HadHeadache, SleepHours: numericPtr(l.SleepHours), Stress: l.Stress,
		})
	}

	return d, nil
}

// pillLimit — наименьший лимит среди обезболивающих аптечки, по умолчанию 10.
func pillLimit(meds []db.Medication) int {
	limit := 0

	for _, m := range meds {
		if m.Archived || m.Class == medPreventive || m.MonthlyLimitDays == nil {
			continue
		}

		if l := int(*m.MonthlyLimitDays); limit == 0 || l < limit {
			limit = l
		}
	}

	if limit == 0 {
		return diary.TriptanLimit
	}

	return limit
}

func (s *Server) getToday(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	u, err := s.user(ctx)
	if err != nil {
		s.fail(w, r, "get user", err)
		return
	}

	now := s.Now().UTC()
	loc := loadLocation(u.Tz)
	today := diary.LocalDate(now, loc)
	from := today.AddDate(0, 0, -historyDays)
	q := db.New(s.Pool)

	d, err := loadDays(ctx, q, u.ID, from, today)
	if err != nil {
		s.fail(w, r, "load days", err)
		return
	}

	// Серия считается с регистрации, но записи задним числом могут быть раньше неё.
	since := diary.LocalDate(u.CreatedAt, loc)
	for _, p := range d.Pains {
		if p.Date.Before(since) {
			since = p.Date
		}
	}

	pain := d.PainByDay()

	var resp todayResponse

	resp.Streak = diary.Streak(pain, today, since)
	resp.BestStreakMonth = diary.BestStreak(pain, today, since)
	resp.Week = diary.Week(pain, today)

	pills, triptan := d.PillDays(diary.MonthStart(today), today)
	resp.PillDays.Count = len(pills)
	resp.PillDays.Warning = diary.WarnPills(len(pills), triptan)

	meds, err := q.ListMedications(ctx, u.ID)
	if err != nil {
		s.fail(w, r, "medications", err)
		return
	}

	resp.PillDays.Limit = pillLimit(meds)

	var list []db.Attack

	last, err := q.LastAttack(ctx, u.ID)
	if err == nil {
		list = append(list, last)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		s.fail(w, r, "last attack", err)
		return
	}

	active, err := q.ActiveAttack(ctx, db.ActiveAttackParams{UserID: u.ID, Since: now.Add(-72 * time.Hour)})
	if err == nil {
		list = append(list, active)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		s.fail(w, r, "active attack", err)
		return
	}

	out, err := attacksJSON(ctx, q, list)
	if err != nil {
		s.fail(w, r, "attacks json", err)
		return
	}

	for i := range out {
		switch {
		case i == 0 && last.ID != 0:
			resp.LastAttack = &out[i]
		default:
			resp.ActiveAttack = &out[i]
		}
	}

	writeJSON(w, http.StatusOK, resp)
}
