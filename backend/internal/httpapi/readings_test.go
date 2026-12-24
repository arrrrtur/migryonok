package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

func line(a attackJSON) string {
	out := make([]string, len(a.Readings))
	for i, r := range a.Readings {
		out[i] = r.At.UTC().Format("02T15:04") + "=" + strconv.Itoa(r.Intensity)
	}

	return strings.Join(out, " ")
}

// Замеры боли: линия, максимум, повтор запроса, правка силы, начала и конца.
func TestReadings(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	c := newAPI(t, 910111, now)
	c.onboard(map[string]any{"name": "Ибупрофен", "kind": "nsaid"})

	var a attackJSON

	c.do(http.MethodPost, "/attacks", map[string]any{"intensity": 4, "started_at": now.Add(-6 * time.Hour)}, http.StatusCreated, &a)

	path := "/attacks/" + itoa(a.ID)
	measure := func(ago time.Duration, v int, key string, code int) {
		t.Helper()

		body := map[string]any{"intensity": v, "at": now.Add(-ago)}
		if key != "" {
			body["client_id"] = key
		}

		if code == http.StatusCreated {
			c.do(http.MethodPost, path+"/readings", body, code, &a)
			return
		}

		c.do(http.MethodPost, path+"/readings", body, code, nil)
	}
	check := func(name, want string, peak int16) {
		t.Helper()

		if got := line(a); got != want || a.Intensity != peak {
			t.Fatalf("%s: %q peak %d, want %q peak %d", name, got, a.Intensity, want, peak)
		}
	}

	const key = "0b1c2d3e-4f5a-4b6c-8d7e-9f0a1b2c3d4e"

	measure(4*time.Hour, 6, key, http.StatusCreated)
	measure(4*time.Hour-2*time.Minute, 7, "", http.StatusCreated)
	check("подбор за 5 минут", "03T06:00=4 03T08:00=7", 7)
	measure(4*time.Hour, 6, key, http.StatusCreated)
	check("повтор запроса", "03T06:00=4 03T08:00=7", 7)
	measure(time.Hour, 2, "", http.StatusCreated)
	check("боль стихла", "03T06:00=4 03T08:00=7 03T11:00=2", 7)

	measure(7*time.Hour, 5, "", http.StatusUnprocessableEntity)
	measure(-time.Hour, 5, "", http.StatusUnprocessableEntity)
	c.do(http.MethodPost, path+"/readings", map[string]any{"intensity": 11}, http.StatusUnprocessableEntity, nil)
	c.do(http.MethodPost, "/attacks/999999999/readings", map[string]any{"intensity": 5}, http.StatusNotFound, nil)

	c.do(http.MethodPatch, path, map[string]any{"intensity": 5, "started_at": now.Add(-5 * time.Hour)}, http.StatusOK, &a)
	check("сила и начало в форме", "03T07:00=4 03T08:00=5 03T11:00=2", 5)

	// Конец раньше последних замеров: они не считаются, но возвращаются, когда конец исправят.
	c.do(http.MethodPatch, path, map[string]any{"ended_at": now.Add(-4*time.Hour - 30*time.Minute)}, http.StatusOK, &a)
	check("конец раньше максимума", "03T07:00=4", 4)
	measure(time.Hour, 5, "", http.StatusUnprocessableEntity)
	c.do(http.MethodPatch, path, map[string]any{"ended_at": now}, http.StatusOK, &a)
	check("конец исправлен", "03T07:00=4 03T08:00=5 03T11:00=2", 5)
}

// 72 часа считаются от последней отметки, а о приступе, который закрылся без конца, спрашивает главная.
func TestUnfinishedAttack(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	c := newAPI(t, 910112, now)
	c.onboard()

	var (
		a     attackJSON
		today todayResponse
	)

	c.do(http.MethodPost, "/attacks", map[string]any{"intensity": 4, "started_at": now.Add(-70 * time.Hour)}, http.StatusCreated, &a)

	path := "/attacks/" + itoa(a.ID)
	c.do(http.MethodPost, path+"/readings", map[string]any{"intensity": 5, "at": now.Add(-20 * time.Hour)}, http.StatusCreated, &a)

	if !a.SeenAt.Equal(now.Add(-20 * time.Hour)) {
		t.Fatalf("seen_at: %s", a.SeenAt)
	}

	q := db.New(c.pool)
	ctx := context.Background()
	expire := func(at time.Time) {
		t.Helper()

		if _, err := q.ExpireOngoing(ctx, at.Add(-diary.ActiveWindow)); err != nil {
			t.Fatal(err)
		}
	}

	expire(now.Add(10 * time.Hour)) // 80 часов от начала, 30 от замера
	c.do(http.MethodPatch, path, map[string]any{"note": "x"}, http.StatusOK, &a)
	c.do(http.MethodGet, "/today", nil, http.StatusOK, &today)

	if a.EndUnknown || today.ActiveAttack == nil || today.UnfinishedAttack != nil {
		t.Fatalf("long attack must stay ongoing: %+v", today)
	}

	expire(now.Add(53 * time.Hour))
	c.do(http.MethodGet, "/today", nil, http.StatusOK, &today)

	// Последний день боли — день замера, а не только день начала.
	if today.ActiveAttack != nil || today.UnfinishedAttack == nil || *today.UnfinishedAttack.LastDate != "2026-12-09" {
		t.Fatalf("expired: %+v", today)
	}

	c.do(http.MethodPatch, path, map[string]any{"end_dismissed": true}, http.StatusOK, &a)
	c.do(http.MethodGet, "/today", nil, http.StatusOK, &today)

	if today.UnfinishedAttack != nil || !a.EndUnknown {
		t.Fatalf("dismissed: %+v", today.UnfinishedAttack)
	}
}

func TestLooseIntake(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	c := newAPI(t, 910113, now)
	c.onboard(map[string]any{"name": "Ибупрофен", "kind": "nsaid"})

	var meds []medicationJSON

	c.do(http.MethodGet, "/medications", nil, http.StatusOK, &meds)

	var (
		first, again intakeJSON
		today        todayResponse
	)

	body := map[string]any{"medication_id": meds[0].ID, "client_id": "0b1c2d3e-4f5a-4b6c-8d7e-9f0a1b2c3d4e"}
	c.do(http.MethodPost, "/intakes", body, http.StatusCreated, &first)
	c.do(http.MethodPost, "/intakes", body, http.StatusCreated, &again)
	c.do(http.MethodPost, "/intakes", map[string]any{"medication_id": 999999999}, http.StatusUnprocessableEntity, nil)
	c.do(http.MethodGet, "/today", nil, http.StatusOK, &today)

	if first.AttackID != nil || again.ID != first.ID || today.PillDays.Count != 1 || today.LastAttack != nil {
		t.Fatalf("intake: %+v %+v, days %d", first, again, today.PillDays.Count)
	}

	c.do(http.MethodDelete, "/intakes/"+itoa(first.ID), nil, http.StatusNoContent, nil)
	c.do(http.MethodGet, "/today", nil, http.StatusOK, &today)

	if today.PillDays.Count != 0 {
		t.Fatalf("deleted intake still counted: %d", today.PillDays.Count)
	}
}
