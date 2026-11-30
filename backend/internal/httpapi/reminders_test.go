package httpapi

import (
	"net/http"
	"testing"
	"time"
)

func TestRemindersAPI(t *testing.T) {
	now := time.Date(2026, 11, 29, 8, 0, 0, 0, time.UTC) // 11:00 по Москве
	c := newAPI(t, 910007, now)
	c.onboard(map[string]any{"name": "Суматриптан", "kind": "triptan"})

	var st remindersJSON

	c.do(http.MethodGet, "/reminders", nil, http.StatusOK, &st)

	if !st.DailyCheckin.Enabled || st.DailyCheckin.LocalTime != "21:00" || st.DailyCheckin.DaysMask != 127 ||
		!st.WeeklySummary.Enabled || !st.MedFollowup.Enabled || st.Pressure.Enabled {
		t.Fatalf("defaults: %+v", st)
	}

	if !st.NextCheckinAt.Equal(time.Date(2026, 11, 29, 18, 0, 0, 0, time.UTC)) {
		t.Fatalf("next: %v", st.NextCheckinAt)
	}

	// 15:00 по Москве = 12:00 UTC, только будни: сегодня воскресенье → понедельник.
	c.do(http.MethodPatch, "/reminders", map[string]any{
		"daily_checkin": map[string]any{"local_time": "15:00", "days_mask": 0b0011111},
		"med_followup":  map[string]any{"enabled": false},
		"pressure":      map[string]any{"enabled": true},
	}, http.StatusOK, &st)

	if st.DailyCheckin.LocalTime != "15:00" || !st.NextCheckinAt.Equal(time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)) ||
		st.MedFollowup.Enabled || !st.Pressure.Enabled {
		t.Fatalf("patched: %+v next %v", st, st.NextCheckinAt)
	}

	// Смена пояса пересчитывает время «на часах»: 15:00 в Бишкеке = 09:00 UTC.
	c.do(http.MethodPut, "/me/timezone", map[string]any{"tz": "Asia/Bishkek"}, http.StatusNoContent, nil)
	c.do(http.MethodGet, "/reminders", nil, http.StatusOK, &st)

	if st.Tz != "Asia/Bishkek" || !st.NextCheckinAt.Equal(time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("after tz: %+v next %v", st, st.NextCheckinAt)
	}

	// Выключение и ошибки.
	c.do(http.MethodPatch, "/reminders", map[string]any{"daily_checkin": map[string]any{"enabled": false}}, http.StatusOK, &st)

	if st.DailyCheckin.Enabled || st.NextCheckinAt != nil {
		t.Fatalf("disabled: %+v", st)
	}

	c.do(http.MethodPatch, "/reminders", map[string]any{"daily_checkin": map[string]any{"days_mask": 0}}, http.StatusUnprocessableEntity, nil)
	c.do(http.MethodPatch, "/reminders", map[string]any{"daily_checkin": map[string]any{"local_time": "25:00"}}, http.StatusUnprocessableEntity, nil)

	// «Помогло ли лекарство» выключено — вопрос после приёма не создаётся.
	var kit []medicationJSON

	c.do(http.MethodGet, "/medications", nil, http.StatusOK, &kit)
	c.do(http.MethodPost, "/attacks", map[string]any{"intensity": 5, "intakes": []map[string]any{{"medication_id": kit[0].ID}}}, http.StatusCreated, nil)

	var n int

	_ = c.pool.QueryRow(t.Context(), "SELECT count(*) FROM reminders WHERE user_id = $1 AND kind = 'med_followup'", c.userID).Scan(&n)
	if n != 0 {
		t.Fatalf("followups with setting off: %d", n)
	}
}
