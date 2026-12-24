package httpapi

import (
	"net/http"
	"testing"
	"time"
)

func TestInsights(t *testing.T) {
	now := time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC)
	c := newAPI(t, 910031, now)
	c.onboard(map[string]any{"name": "Ибупрофен", "dose": "400 мг", "kind": "nsaid"})
	_, _ = c.pool.Exec(t.Context(), "UPDATE users SET created_at = '2026-10-01', tz = 'Europe/Moscow' WHERE id = $1", c.userID)
	_, _ = c.pool.Exec(t.Context(), `INSERT INTO day_logs (user_id, local_date, had_headache)
		SELECT $1, d::date, false FROM generate_series('2026-11-01'::date, '2026-12-23'::date, interval '1 day') AS d`, c.userID)

	// 20:30 UTC — 23:30 по Москве: ночь того же дня.
	for _, day := range []time.Time{
		time.Date(2026, 12, 3, 20, 30, 0, 0, time.UTC), time.Date(2026, 11, 5, 20, 30, 0, 0, time.UTC), time.Date(2026, 11, 7, 20, 0, 0, 0, time.UTC),
	} {
		c.do(http.MethodPost, "/attacks", map[string]any{
			"intensity": 6, "started_at": day, "ended_at": day.Add(20 * time.Minute),
		}, http.StatusCreated, nil)
	}

	var got insightsJSON

	c.do(http.MethodGet, "/insights", nil, http.StatusOK, &got)

	cmp := got.Comparison
	if cmp == nil || !cmp.Reliable || cmp.Cur.PainDays != 1 || cmp.Prev.PainDays != 2 || cmp.Cur.Days != 23 || cmp.Cur.Filled != 23 {
		t.Fatalf("comparison: %+v", cmp)
	}

	if len(got.Months) != 3 || got.Months[2].AvgDurationMin == nil || *got.Months[2].AvgDurationMin != 20 || got.Courses == nil {
		t.Fatalf("months: %+v", got)
	}

	if got.DayParts.Night != 3 || got.Cycle != nil {
		t.Fatalf("parts: %+v, cycle %+v", got.DayParts, got.Cycle)
	}

	// Календарь показывает ту же заполненность.
	var cal calendarResponse

	c.do(http.MethodGet, "/calendar?month=2026-12", nil, http.StatusOK, &cal)

	if f := cal.Summary.Fill; f == nil || f.Days != 23 || f.Filled != 23 {
		t.Fatalf("calendar fill: %+v", f)
	}
}
