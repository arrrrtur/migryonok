package httpapi

import (
	"net/http"
	"testing"
	"time"
)

func TestPreventiveCourseAndDoses(t *testing.T) {
	now := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC) // 12:00 по Москве
	c := newAPI(t, 910042, now)
	c.onboard()

	// Курс профилактики: даты сохраняются и отдаются в аптечке.
	var med medicationJSON

	c.do(http.MethodPost, "/medications", map[string]any{
		"name": "Эренумаб", "dose": "140 мг", "kind": "preventive", "course_started_on": "2026-10-01",
	}, http.StatusOK, &med)

	if med.CourseStartedOn == nil || *med.CourseStartedOn != "2026-10-01" || med.CourseEndedOn != nil ||
		med.Reminder == nil || med.Reminder.IntervalDays != nil {
		t.Fatalf("created: %+v reminder %+v", med, med.Reminder)
	}

	id := itoa(med.ID)
	c.do(http.MethodPatch, "/medications/"+id, map[string]any{"course_ended_on": "2026-09-01"}, http.StatusUnprocessableEntity, nil)
	c.do(http.MethodPost, "/medications", map[string]any{
		"name": "Ботокс", "kind": "preventive", "course_started_on": "2026-10-01", "course_ended_on": "2026-09-01",
	}, http.StatusUnprocessableEntity, nil)
	c.do(http.MethodPatch, "/medications/"+id, map[string]any{"course_started_on": "1 октября"}, http.StatusUnprocessableEntity, nil)

	// Уколы раз в 28 дней: последний 12 ноября → следующий 10 декабря, напоминание накануне в 10:00.
	put := func(body map[string]any, code int) medicationJSON {
		t.Helper()

		var out medicationJSON

		c.do(http.MethodPut, "/medications/"+id+"/reminder", body, code, &out)

		return out
	}

	med = put(map[string]any{"enabled": true, "local_time": "10:00", "interval_days": 28, "last_dose_on": "2026-11-12"}, http.StatusOK)

	r := med.Reminder
	if !r.Enabled || r.IntervalDays == nil || *r.IntervalDays != 28 || *r.LastDoseOn != "2026-11-12" || *r.NextDoseOn != "2026-12-10" {
		t.Fatalf("interval: %+v", r)
	}

	var next time.Time

	_ = c.pool.QueryRow(t.Context(), "SELECT next_fire_at FROM reminders WHERE medication_id = $1", med.ID).Scan(&next)
	if !next.Equal(time.Date(2026, 12, 9, 7, 0, 0, 0, time.UTC)) {
		t.Fatalf("next_fire_at %v", next)
	}

	// Старый клиент присылает только enabled и local_time: режим и даты не меняются.
	med = put(map[string]any{"enabled": true, "local_time": "11:00"}, http.StatusOK)
	if r := med.Reminder; r.LocalTime != "11:00" || r.IntervalDays == nil || *r.NextDoseOn != "2026-12-10" {
		t.Fatalf("old client: %+v", r)
	}

	put(map[string]any{"enabled": true, "local_time": "10:00", "interval_days": 1}, http.StatusUnprocessableEntity)
	put(map[string]any{"enabled": true, "local_time": "10:00", "last_dose_on": "2026-12-01"}, http.StatusUnprocessableEntity)

	// Явный null — обратно каждый день.
	med = put(map[string]any{"enabled": true, "local_time": "09:00", "interval_days": nil}, http.StatusOK)
	if r := med.Reminder; r.IntervalDays != nil || r.NextDoseOn != nil || r.LocalTime != "09:00" {
		t.Fatalf("daily: %+v", r)
	}

	// «Было — стало»: июль–сентябрь 9 + 10 + 9 дней с болью, октябрь 5, ноябрь 3.
	for _, m := range []struct {
		month time.Month
		n     int
	}{{time.July, 9}, {time.August, 10}, {time.September, 9}, {time.October, 5}, {time.November, 3}} {
		for d := 1; d <= m.n; d++ {
			started := time.Date(2026, m.month, d, 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
			c.do(http.MethodPost, "/attacks", map[string]any{
				"intensity": 5, "started_at": started, "duration_bucket": "1to4h",
			}, http.StatusCreated, nil)
		}
	}

	var st statsJSON

	c.do(http.MethodGet, "/stats?period=1m", nil, http.StatusOK, &st)

	if len(st.Courses) != 1 {
		t.Fatalf("courses: %+v", st.Courses)
	}

	cs := st.Courses[0]
	if cs.Medication != "Эренумаб 140 мг" || cs.StartedOn != "2026-10-01" || cs.Before == nil || *cs.Before != 9.1 ||
		cs.After != 3.9 || cs.ChangePct == nil || *cs.ChangePct != -57 || len(cs.Bars) != 5 || cs.MonthsToReview != 1 {
		t.Fatalf("course: %+v", cs)
	}

	// Архивный курс в «Динамике» не показывается.
	c.do(http.MethodPatch, "/medications/"+id, map[string]any{"archived": true}, http.StatusOK, nil)
	c.do(http.MethodGet, "/stats?period=1m", nil, http.StatusOK, &st)

	if len(st.Courses) != 0 {
		t.Fatalf("archived course shown: %+v", st.Courses)
	}
}
