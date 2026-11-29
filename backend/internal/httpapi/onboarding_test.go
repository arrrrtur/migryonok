package httpapi

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestOnboardingAndKit(t *testing.T) {
	now := time.Date(2026, 11, 29, 8, 0, 0, 0, time.UTC) // 11:00 по Москве
	c := newAPI(t, 910001, now)

	var me meResponse

	c.do(http.MethodGet, "/me", nil, http.StatusOK, &me)

	if me.Onboarded || me.Tz != "Europe/Moscow" {
		t.Fatalf("new user: %+v", me)
	}

	c.do(http.MethodPost, "/onboarding", map[string]any{
		"tz": "Europe/Moscow", "checkin_time": "21:00", "write_access": true,
		"medications": []map[string]any{
			{"name": "Суматриптан", "dose": "50 мг", "kind": "triptan"},
			{"name": "Ибупрофен", "dose": "400 мг", "kind": "nsaid"},
		},
	}, http.StatusOK, &me)

	if !me.Onboarded {
		t.Fatal("onboarded must be true")
	}

	var kit []medicationJSON

	c.do(http.MethodGet, "/medications", nil, http.StatusOK, &kit)

	if len(kit) != 2 || *kit[0].MonthlyLimitDays != 10 || *kit[1].MonthlyLimitDays != 15 || kit[1].Kind != "nsaid" {
		t.Fatalf("kit: %+v", kit)
	}

	// Ежедневный вопрос на 21:00 по Москве = 18:00 UTC сегодня; итоги недели — вс 20:00 = 17:00 UTC.
	checkReminder(t, c, "daily_checkin", time.Date(2026, 11, 29, 18, 0, 0, 0, time.UTC))
	checkReminder(t, c, "weekly_summary", time.Date(2026, 11, 29, 17, 0, 0, 0, time.UTC))

	// Повторный онбординг не создаёт дублей напоминаний.
	c.onboard()
	checkReminder(t, c, "daily_checkin", time.Date(2026, 11, 29, 18, 0, 0, 0, time.UTC))

	// Профилактика с напоминанием, архив, явный null в лимите.
	var med medicationJSON

	c.do(http.MethodPost, "/medications", map[string]any{"name": "Магний B6", "kind": "preventive"}, http.StatusOK, &med)

	if med.MonthlyLimitDays != nil || med.Reminder == nil || med.Reminder.Enabled {
		t.Fatalf("preventive: %+v", med)
	}

	c.do(http.MethodPut, "/medications/"+itoa(med.ID)+"/reminder", map[string]any{"enabled": true, "local_time": "09:00"}, http.StatusOK, &med)

	if !med.Reminder.Enabled || med.Reminder.LocalTime != "09:00" {
		t.Fatalf("reminder: %+v", med.Reminder)
	}

	c.do(http.MethodPatch, "/medications/"+itoa(kit[1].ID), map[string]any{"archived": true, "monthly_limit_days": nil}, http.StatusOK, &med)

	if !med.Archived || med.MonthlyLimitDays != nil {
		t.Fatalf("patched: %+v", med)
	}

	c.do(http.MethodPut, "/medications/"+itoa(kit[0].ID)+"/reminder", map[string]any{"enabled": true, "local_time": "09:00"}, http.StatusUnprocessableEntity, nil)
	c.do(http.MethodPost, "/medications", map[string]any{"name": "X", "kind": "magic"}, http.StatusUnprocessableEntity, nil)

	// Удаление всех данных: следующее открытие начинается с онбординга.
	c.do(http.MethodDelete, "/me", nil, http.StatusNoContent, nil)
	c.do(http.MethodGet, "/me", nil, http.StatusOK, &me)

	if me.Onboarded {
		t.Fatal("after delete onboarding must start again")
	}

	c.do(http.MethodGet, "/medications", nil, http.StatusOK, &kit)

	if len(kit) != 0 {
		t.Fatalf("kit after delete: %+v", kit)
	}
}

func checkReminder(t *testing.T, c *apiClient, kind string, want time.Time) {
	t.Helper()

	var (
		n    int
		next time.Time
	)

	err := testPool(t).QueryRow(context.Background(),
		"SELECT count(*), max(next_fire_at) FROM reminders WHERE user_id = $1 AND kind = $2", c.userID, kind,
	).Scan(&n, &next)
	if err != nil {
		t.Fatal(err)
	}

	if n != 1 || !next.Equal(want) {
		t.Fatalf("%s: count %d next %s, want 1 at %s", kind, n, next, want)
	}
}
