package httpapi

import (
	"net/http"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

type calendarDay struct {
	Date         string `json:"date"`
	MaxIntensity *int   `json:"max_intensity"`
	HadMed       bool   `json:"had_med"`
	PainFree     bool   `json:"pain_free"`
	// HadPain — в день была боль: приступ или ответ «болела» в чек-ине без приступа.
	HadPain bool `json:"had_pain"`
	// CycleStart — в этот день начались месячные (только при включённом отслеживании цикла).
	CycleStart bool         `json:"cycle_start"`
	Attacks    []attackJSON `json:"attacks"`
	// SleepHours и Stress — ответы вечернего чек-ина, если были.
	SleepHours *float64 `json:"sleep_hours,omitempty"`
	Stress     *int16   `json:"stress,omitempty"`
}

type calendarResponse struct {
	Month   string             `json:"month"`
	Days    []calendarDay      `json:"days"`
	Summary diary.MonthSummary `json:"summary"`
}

// getCalendar — месяц ?month=YYYY-MM: дни с силой боли, лекарствами и записями, итоги.
func (s *Server) getCalendar(w http.ResponseWriter, r *http.Request) {
	month, err := time.Parse("2006-01", r.URL.Query().Get("month"))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "bad month")
		return
	}

	ctx := r.Context()
	uid := userID(ctx)
	from, to := diary.MonthStart(month), diary.MonthEnd(month)
	q := db.New(s.Pool)

	u, err := q.GetUser(ctx, uid)
	if err != nil {
		s.fail(w, r, "get user", err)
		return
	}

	cycle := map[time.Time]bool{}

	if u.TrackCycle {
		starts, err := q.CycleStarts(ctx, db.CycleStartsParams{UserID: uid, FromDate: from, ToDate: to})
		if err != nil {
			s.fail(w, r, "cycle starts", err)
			return
		}

		for _, d := range starts {
			cycle[d] = true
		}
	}

	today := diary.LocalDate(s.Now(), loadLocation(u.Tz))

	d, err := loadDays(ctx, q, uid, from, to, today)
	if err != nil {
		s.fail(w, r, "load days", err)
		return
	}

	list, err := q.ListAttacksByDates(ctx, db.ListAttacksByDatesParams{UserID: uid, FromDate: from, ToDate: to})
	if err != nil {
		s.fail(w, r, "attacks", err)
		return
	}

	recs := make([]db.Attack, len(list))
	for i, row := range list {
		recs[i] = row.Attack
	}

	attacks, err := attacksJSON(ctx, q, recs)
	if err != nil {
		s.fail(w, r, "attacks json", err)
		return
	}

	// Приступ виден в каждом своём дне.
	byDay := map[diary.Date][]attackJSON{}

	for i, row := range list {
		for _, day := range diary.SpanDays(row.Attack.LocalDate, row.SpanEnd, today) {
			byDay[day] = append(byDay[day], attacks[i])
		}
	}

	logs := make(map[diary.Date]diary.DayLog, len(d.Logs))
	for _, l := range d.Logs {
		logs[l.Date] = l
	}

	pain := d.PainByDay()
	free := d.PainFreeDays()
	pills, _ := d.PillDays(from, to)

	first, err := firstDate(ctx, q, u)
	if err != nil {
		s.fail(w, r, "first date", err)
		return
	}

	resp := calendarResponse{Month: month.Format("2006-01"), Summary: diary.Summarize(d, from, to)}

	fill := d.Filled(from, to, first, today)
	resp.Summary.Fill = &fill

	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		key := day.Format(time.DateOnly)
		cd := calendarDay{
			Date: key, HadMed: pills[day], PainFree: free[day], CycleStart: cycle[day], Attacks: nonNil(byDay[day]),
			SleepHours: logs[day].SleepHours, Stress: logs[day].Stress,
		}

		if v, ok := pain[day]; ok {
			cd.HadPain = true
			if v >= 0 {
				cd.MaxIntensity = &v
			}
		}

		resp.Days = append(resp.Days, cd)
	}

	writeJSON(w, http.StatusOK, resp)
}
