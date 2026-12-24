package httpapi

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestAttacksAPI(t *testing.T) {
	now := time.Date(2026, 11, 29, 15, 40, 0, 0, time.UTC) // 18:40 по Москве
	c := newAPI(t, 910002, now)
	c.onboard(
		map[string]any{"name": "Суматриптан", "dose": "50 мг", "kind": "triptan"},
		map[string]any{"name": "Магний", "kind": "preventive"},
	)

	var kit []medicationJSON

	c.do(http.MethodGet, "/medications", nil, http.StatusOK, &kit)

	var trs []triggerJSON

	c.do(http.MethodGet, "/triggers", nil, http.StatusOK, &trs)

	if len(trs) != 9 || trs[0].Title != "Недосып" || trs[8].Title != "Духота" {
		t.Fatalf("system triggers: %+v", trs)
	}

	// Минимальная запись в 3 тапа: только сила, приступ идёт.
	var a attackJSON

	c.do(http.MethodPost, "/attacks", map[string]any{"intensity": 6}, http.StatusCreated, &a)

	if a.EndedAt != nil || *a.DurationBucket != "ongoing" || !a.StartedAt.Equal(now) || a.LocalDate != "2026-11-29" {
		t.Fatalf("minimal: %+v", a)
	}

	// Подробная запись задним числом: вчера, 1–4 ч, приём триптана и профилактики.
	started := time.Date(2026, 11, 28, 21, 30, 0, 0, time.UTC) // 00:30 29-го по Москве
	taken := now.Add(-30 * time.Minute)

	var full attackJSON

	c.do(http.MethodPost, "/attacks", map[string]any{
		"intensity": 7, "started_at": started, "duration_bucket": "1to4h",
		"zones":     []map[string]any{{"id": "temple_l", "level": 2}, {"id": "eye_l", "level": 1}},
		"character": []string{"pulsating"}, "symptoms": []string{"photophobia"}, "radiates": []string{"eye"},
		"side_pattern": "always_same", "trigger_ids": []int64{trs[0].ID, trs[2].ID}, "note": "  заметка ",
		"intakes": []map[string]any{
			{"medication_id": kit[0].ID, "qty": 1, "taken_at": taken},
			{"medication_id": kit[1].ID},
		},
	}, http.StatusCreated, &full)

	if full.LocalDate != "2026-11-29" || !full.EndedAt.Equal(started.Add(4*time.Hour)) || full.Note != "заметка" ||
		len(full.Zones) != 2 || len(full.TriggerIDs) != 2 || len(full.Intakes) != 2 {
		t.Fatalf("full: %+v", full)
	}

	// Вопрос «помогло?» только для триптана, на taken_at + 2 ч.
	var (
		n    int
		fire time.Time
	)

	_ = c.pool.QueryRow(context.Background(),
		"SELECT count(*), max(next_fire_at) FROM reminders WHERE user_id = $1 AND kind = 'med_followup'", c.userID).Scan(&n, &fire)

	if n != 1 || !fire.Equal(taken.Add(FollowupDelay)) {
		t.Fatalf("followups: %d at %s", n, fire)
	}

	// Ответ «помогло» выключает вопрос.
	var in intakeJSON

	c.do(http.MethodPatch, "/intakes/"+itoa(full.Intakes[0].ID), map[string]any{"relief": "partial"}, http.StatusOK, &in)

	if *in.Relief != "partial" {
		t.Fatalf("relief: %+v", in)
	}

	_ = c.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM reminders WHERE user_id = $1 AND kind = 'med_followup' AND enabled", c.userID).Scan(&n)
	if n != 0 {
		t.Fatal("followup must be disabled after answer")
	}

	// PATCH: смена силы меняет максимум замеров, end закрывает приступ, null очищает сторону.
	c.do(http.MethodPatch, "/attacks/"+itoa(a.ID), map[string]any{"intensity": 4, "end": true}, http.StatusOK, &a)

	if a.Intensity != 4 || len(a.Readings) != 1 || a.Readings[0].Intensity != 4 || a.EndedAt == nil || !a.EndedAt.Equal(now) {
		t.Fatalf("patched: %+v", a)
	}

	c.do(http.MethodPatch, "/attacks/"+itoa(full.ID), map[string]any{"side_pattern": nil, "trigger_ids": []int64{}}, http.StatusOK, &full)

	if full.SidePattern != nil || len(full.TriggerIDs) != 0 || len(full.Zones) != 2 {
		t.Fatalf("patched full: %+v", full)
	}

	// Список по локальным датам.
	var list []attackJSON

	c.do(http.MethodGet, "/attacks?from=2026-11-29&to=2026-11-29", nil, http.StatusOK, &list)

	if len(list) != 2 {
		t.Fatalf("list: %d", len(list))
	}

	// Ошибки валидации.
	c.do(http.MethodPost, "/attacks", map[string]any{}, http.StatusUnprocessableEntity, nil)
	c.do(http.MethodPost, "/attacks", map[string]any{"intensity": 11}, http.StatusUnprocessableEntity, nil)
	c.do(http.MethodPost, "/attacks", map[string]any{"intensity": 5, "zones": []map[string]any{
		{"id": "fore_c", "level": 2}, {"id": "crown", "level": 2},
	}}, http.StatusUnprocessableEntity, nil)
	c.do(http.MethodPost, "/attacks", map[string]any{"intensity": 5, "intakes": []map[string]any{{"medication_id": 999999}}}, http.StatusUnprocessableEntity, nil)

	// Удаление приступа удаляет и его приёмы: счётчик дней в аптечке обнуляется.
	c.do(http.MethodGet, "/medications", nil, http.StatusOK, &kit)

	if kit[0].DaysThisMonth != 1 {
		t.Fatalf("days before delete: %+v", kit[0])
	}

	c.do(http.MethodDelete, "/attacks/"+itoa(full.ID), nil, http.StatusNoContent, nil)
	c.do(http.MethodGet, "/attacks/"+itoa(full.ID), nil, http.StatusNotFound, nil)
	_ = c.pool.QueryRow(context.Background(), "SELECT count(*) FROM med_intakes WHERE user_id = $1", c.userID).Scan(&n)

	if n != 0 {
		t.Fatalf("intakes after delete: %d", n)
	}

	_ = c.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM reminders WHERE user_id = $1 AND kind = 'med_followup'", c.userID).Scan(&n)

	if n != 0 {
		t.Fatalf("followups after delete: %d", n)
	}

	c.do(http.MethodGet, "/medications", nil, http.StatusOK, &kit)

	for _, m := range kit {
		if m.DaysThisMonth != 0 {
			t.Fatalf("days after delete: %+v", m)
		}
	}

	// Свой триггер: дубликат без учёта регистра, частые триггеры первыми.
	var tr, dup triggerJSON

	c.do(http.MethodPost, "/triggers", map[string]any{"title": "Шоколад"}, http.StatusOK, &tr)
	c.do(http.MethodPost, "/triggers", map[string]any{"title": "шоколад"}, http.StatusOK, &dup)

	if tr.ID != dup.ID || tr.Code != nil {
		t.Fatalf("dup trigger: %+v %+v", tr, dup)
	}

	c.do(http.MethodPost, "/attacks", map[string]any{"intensity": 3, "trigger_ids": []int64{tr.ID}}, http.StatusCreated, nil)
	c.do(http.MethodGet, "/triggers", nil, http.StatusOK, &trs)

	if trs[0].ID != tr.ID {
		t.Fatalf("frequent first: %+v", trs[0])
	}
}

func TestQuietModeAPI(t *testing.T) {
	now := time.Date(2026, 11, 29, 15, 40, 0, 0, time.UTC)
	c := newAPI(t, 910003, now)
	c.onboard(map[string]any{"name": "Суматриптан", "dose": "50 мг", "kind": "triptan"})

	var kit []medicationJSON

	c.do(http.MethodGet, "/medications", nil, http.StatusOK, &kit)

	if kit[0].LastTakenAt != nil {
		t.Fatal("no intakes yet")
	}

	var a attackJSON

	c.do(http.MethodPost, "/attacks", map[string]any{"intensity": 6, "quiet_mode_used": true}, http.StatusCreated, &a)
	c.do(http.MethodPost, "/attacks/"+itoa(a.ID)+"/intakes", map[string]any{"medication_id": kit[0].ID}, http.StatusCreated, nil)
	c.do(http.MethodGet, "/medications", nil, http.StatusOK, &kit)

	if kit[0].LastTakenAt == nil || !kit[0].LastTakenAt.Equal(now) {
		t.Fatalf("last_taken_at: %v", kit[0].LastTakenAt)
	}

	var rest struct {
		FireAt time.Time `json:"fire_at"`
	}

	c.do(http.MethodPost, "/attacks/"+itoa(a.ID)+"/rest", nil, http.StatusCreated, &rest)

	if !rest.FireAt.Equal(now.Add(RestDelay)) {
		t.Fatalf("rest fire_at %s", rest.FireAt)
	}

	var n int

	_ = c.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM reminders WHERE user_id = $1 AND kind = 'rest_check' AND attack_id = $2", c.userID, a.ID).Scan(&n)
	if n != 1 {
		t.Fatalf("rest reminders: %d", n)
	}

	c.do(http.MethodPatch, "/attacks/"+itoa(a.ID), map[string]any{"end": true}, http.StatusOK, nil)
	c.do(http.MethodPost, "/attacks/"+itoa(a.ID)+"/rest", nil, http.StatusUnprocessableEntity, nil)
}
