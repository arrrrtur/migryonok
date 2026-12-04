package httpapi

import (
	"net/http"
	"testing"
	"time"
)

// TestAttackClientID — повтор POST /attacks с тем же client_id (очередь записей без сети,
// потерянный ответ) возвращает уже созданный приступ, не создавая второй.
func TestAttackClientID(t *testing.T) {
	now := time.Date(2026, 12, 4, 11, 20, 0, 0, time.UTC) // 14:20 по Москве
	c := newAPI(t, 910091, now)
	c.onboard(map[string]any{"name": "Суматриптан", "dose": "50 мг", "kind": "triptan"})

	var kit []medicationJSON

	c.do(http.MethodGet, "/medications", nil, http.StatusOK, &kit)

	body := map[string]any{
		"intensity": 6, "client_id": "8a3f2c1e-5b7d-4e9a-a1c2-3d4e5f6a7b8c",
		"intakes": []map[string]any{{"medication_id": kit[0].ID, "qty": 1, "taken_at": now}},
	}

	var first, again attackJSON

	c.do(http.MethodPost, "/attacks", body, http.StatusCreated, &first)
	c.do(http.MethodPost, "/attacks", body, http.StatusOK, &again)

	if again.ID != first.ID || len(again.Intakes) != 1 {
		t.Fatalf("retry: first %+v, again %+v", first, again)
	}

	// Тот же client_id у другого пользователя — его собственный приступ.
	other := newAPI(t, 910092, now)
	other.onboard()

	var foreign attackJSON

	other.do(http.MethodPost, "/attacks", map[string]any{"intensity": 3, "client_id": body["client_id"]},
		http.StatusCreated, &foreign)

	if foreign.ID == first.ID {
		t.Fatalf("client_id shared between users")
	}

	// Без client_id — как раньше, каждый запрос создаёт приступ.
	var a, b attackJSON

	c.do(http.MethodPost, "/attacks", map[string]any{"intensity": 4}, http.StatusCreated, &a)
	c.do(http.MethodPost, "/attacks", map[string]any{"intensity": 4}, http.StatusCreated, &b)

	if a.ID == b.ID {
		t.Fatal("attacks without client_id merged")
	}

	var list []attackJSON

	c.do(http.MethodGet, "/attacks?from=2026-12-04&to=2026-12-04", nil, http.StatusOK, &list)

	if len(list) != 3 {
		t.Fatalf("want 3 attacks, got %d", len(list))
	}

	var med []medicationJSON

	c.do(http.MethodGet, "/medications", nil, http.StatusOK, &med)

	if med[0].DaysThisMonth != 1 {
		t.Fatalf("intake duplicated: %+v", med[0])
	}

	c.do(http.MethodPost, "/attacks", map[string]any{"intensity": 4, "client_id": "nope"}, http.StatusUnprocessableEntity, nil)
}
