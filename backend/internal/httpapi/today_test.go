package httpapi

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestTodayAndCalendar(t *testing.T) {
	now := time.Date(2026, 11, 29, 15, 40, 0, 0, time.UTC) // 18:40 по Москве
	c := newAPI(t, 910004, now)
	c.onboard(
		map[string]any{"name": "Суматриптан", "dose": "50 мг", "kind": "triptan"},
		map[string]any{"name": "Ибупрофен", "dose": "400 мг", "kind": "nsaid"},
	)
	// Регистрация «в октябре», чтобы серия не упиралась в дату создания.
	_, _ = c.pool.Exec(context.Background(), "UPDATE users SET created_at = '2026-10-01' WHERE id = $1", c.userID)

	var kit []medicationJSON

	c.do(http.MethodGet, "/medications", nil, http.StatusOK, &kit)

	msk, _ := time.LoadLocation("Europe/Moscow")
	add := func(day, intensity int, med int64) {
		start := time.Date(2026, 11, day, 12, 0, 0, 0, msk)
		body := map[string]any{"intensity": intensity, "started_at": start, "duration_bucket": "1to4h"}

		if med != 0 {
			body["intakes"] = []map[string]any{{"medication_id": med, "taken_at": start.Add(20 * time.Minute)}}
		}

		c.do(http.MethodPost, "/attacks", body, http.StatusCreated, nil)
	}
	add(3, 6, kit[1].ID)
	add(4, 3, 0)
	add(9, 7, kit[0].ID)
	add(16, 8, kit[0].ID)
	add(24, 6, kit[1].ID)
	add(28, 4, kit[1].ID)

	var today todayResponse

	c.do(http.MethodGet, "/today", nil, http.StatusOK, &today)

	if today.Streak != 1 || today.BestStreakMonth != 7 || today.PillDays.Count != 5 || today.PillDays.Limit != 10 {
		t.Fatalf("today: streak %d best %d pills %+v", today.Streak, today.BestStreakMonth, today.PillDays)
	}

	if today.LastAttack == nil || today.LastAttack.LocalDate != "2026-11-28" || today.ActiveAttack != nil {
		t.Fatalf("last/active: %+v %+v", today.LastAttack, today.ActiveAttack)
	}

	if w := today.Week; len(w) != 7 || w[1].MaxIntensity == nil || *w[1].MaxIntensity != 6 || w[0].MaxIntensity != nil {
		t.Fatalf("week: %+v", w)
	}

	// Идущий приступ появляется на главной.
	c.do(http.MethodPost, "/attacks", map[string]any{"intensity": 5}, http.StatusCreated, nil)
	c.do(http.MethodGet, "/today", nil, http.StatusOK, &today)

	if today.ActiveAttack == nil || today.Streak != 0 {
		t.Fatalf("active: %+v streak %d", today.ActiveAttack, today.Streak)
	}

	var cal calendarResponse

	c.do(http.MethodGet, "/calendar?month=2026-11", nil, http.StatusOK, &cal)

	if len(cal.Days) != 30 || cal.Summary.PainDays != 7 || cal.Summary.MedDays != 5 {
		t.Fatalf("calendar summary: %+v", cal.Summary)
	}

	d16 := cal.Days[15]
	if d16.Date != "2026-11-16" || *d16.MaxIntensity != 8 || !d16.HadMed || len(d16.Attacks) != 1 {
		t.Fatalf("day 16: %+v", d16)
	}

	if cal.Days[0].MaxIntensity != nil || cal.Days[0].HadMed {
		t.Fatalf("day 1: %+v", cal.Days[0])
	}

	c.do(http.MethodGet, "/calendar?month=nope", nil, http.StatusUnprocessableEntity, nil)
}
