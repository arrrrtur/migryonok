package httpapi

import (
	"net/http"
	"testing"
	"time"
)

// Конец приступа, дни боли и один идущий приступ.
func TestAttackEnd(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC) // 15:00 по Москве
	c := newAPI(t, 910101, now)
	c.onboard(map[string]any{"name": "Ибупрофен", "kind": "nsaid"})

	msk, _ := time.LoadLocation("Europe/Moscow")
	at := func(month time.Month, day, hour int) time.Time {
		return time.Date(2026, month, day, hour, 0, 0, 0, msk)
	}

	post := func(body map[string]any) attackJSON {
		t.Helper()

		body["intensity"] = 6

		var a attackJSON

		c.do(http.MethodPost, "/attacks", body, http.StatusCreated, &a)

		return a
	}
	patch := func(a attackJSON, body map[string]any) attackJSON {
		t.Helper()
		c.do(http.MethodPatch, "/attacks/"+itoa(a.ID), body, http.StatusOK, &a)

		return a
	}

	// Приступ через границу месяца: дни в обоих месяцах, «без боли» внутри него отметить нельзя.
	long := post(map[string]any{"started_at": at(11, 30, 9), "ended_at": at(12, 2, 20), "duration_bucket": "ongoing"})
	if *long.LastDate != "2026-12-02" || *long.DurationBucket != "4to72h" || long.EndUnknown {
		t.Fatalf("long: %+v", long)
	}

	var cal calendarResponse

	c.do(http.MethodGet, "/calendar?month=2026-12", nil, http.StatusOK, &cal)

	if cal.Summary.PainDays != 2 || len(cal.Days[0].Attacks) != 1 || !cal.Days[1].HadPain || cal.Days[2].HadPain {
		t.Fatalf("december: %+v %+v", cal.Summary, cal.Days[:3])
	}

	c.do(http.MethodPut, "/days/2026-12-01/pain-free", nil, http.StatusConflict, nil)

	// «4–72 ч» без конца: день один, длительность не выдумываем.
	unknown := post(map[string]any{"started_at": at(11, 10, 9), "duration_bucket": "4to72h"})
	if !unknown.EndUnknown || unknown.EndedAt != nil || *unknown.LastDate != "2026-11-10" {
		t.Fatalf("unknown: %+v", unknown)
	}

	// Старое приложение присылает тот же чип при правке заметки: ничего не меняется.
	if a := patch(unknown, map[string]any{"note": "x", "duration_bucket": "4to72h"}); !a.EndUnknown || a.EndedAt != nil {
		t.Fatalf("same chip: %+v", a)
	}

	if a := patch(unknown, map[string]any{"ended_at": at(11, 11, 1)}); a.EndUnknown || *a.LastDate != "2026-11-11" {
		t.Fatalf("end set later: %+v", a)
	}

	// Закрытый кнопкой приступ хранит настоящий конец при любой правке.
	closed := post(map[string]any{"started_at": at(12, 3, 11)})
	closed = patch(closed, map[string]any{"end": true})

	if !closed.EndedAt.Equal(now) || *closed.DurationBucket != "1to4h" {
		t.Fatalf("closed: %+v", closed)
	}

	if a := patch(closed, map[string]any{"note": "x", "duration_bucket": "1to4h"}); !a.EndedAt.Equal(now) {
		t.Fatalf("end moved by a note: %+v", a)
	}

	c.do(http.MethodPatch, "/attacks/"+itoa(closed.ID), map[string]any{"started_at": now.Add(time.Minute)}, http.StatusUnprocessableEntity, nil)
	c.do(http.MethodPatch, "/attacks/"+itoa(closed.ID), map[string]any{"ended_at": now.Add(time.Hour)}, http.StatusUnprocessableEntity, nil)

	// Один идущий: новый вытесняет прежний, запись из очереди с более ранним началом не вытесняет.
	first := post(map[string]any{"started_at": at(12, 3, 12)})
	second := post(map[string]any{"started_at": at(12, 3, 14)})
	queued := post(map[string]any{"started_at": at(12, 3, 13)})

	c.do(http.MethodGet, "/attacks/"+itoa(first.ID), nil, http.StatusOK, &first)

	if !first.EndUnknown || !queued.EndUnknown || second.EndUnknown || second.LastDate != nil {
		t.Fatalf("one ongoing: %+v %+v %+v", first, second, queued)
	}

	var today todayResponse

	c.do(http.MethodGet, "/today", nil, http.StatusOK, &today)

	if today.ActiveAttack == nil || today.ActiveAttack.ID != second.ID {
		t.Fatalf("active: %+v", today.ActiveAttack)
	}

	reopen := map[string]any{"duration_bucket": "ongoing", "ended_at": nil}
	c.do(http.MethodPatch, "/attacks/"+itoa(first.ID), reopen, http.StatusConflict, nil)
	patch(second, map[string]any{"end": true})

	if a := patch(first, reopen); a.EndUnknown || a.EndedAt != nil || a.LastDate != nil {
		t.Fatalf("reopened: %+v", a)
	}
}

// Приёмы: повтор запроса, будущее, правка времени, дни приступа с неизвестным концом.
func TestIntakeRules(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	c := newAPI(t, 910102, now)
	c.onboard(map[string]any{"name": "Цитрамон", "kind": "combination"})

	var kit []medicationJSON

	c.do(http.MethodGet, "/medications", nil, http.StatusOK, &kit)

	if *kit[0].MonthlyLimitDays != 10 {
		t.Fatalf("combination limit: %+v", kit[0])
	}

	var a attackJSON

	c.do(http.MethodPost, "/attacks", map[string]any{
		"intensity": 5, "started_at": now.AddDate(0, 0, -3), "duration_bucket": "4to72h",
	}, http.StatusCreated, &a)

	path := "/attacks/" + itoa(a.ID)
	take := map[string]any{"medication_id": kit[0].ID, "client_id": "6d1f0c1e-5a53-4d0c-9a51-0f3f1f5f7a01", "taken_at": now.AddDate(0, 0, -1)}

	var one, two intakeJSON

	c.do(http.MethodPost, path+"/intakes", take, http.StatusCreated, &one)
	c.do(http.MethodPost, path+"/intakes", take, http.StatusCreated, &two)

	if one.ID != two.ID {
		t.Fatalf("repeated intake: %d %d", one.ID, two.ID)
	}

	last := func(want string) {
		t.Helper()
		c.do(http.MethodGet, path, nil, http.StatusOK, &a)

		if len(a.Intakes) > 1 || *a.LastDate != want {
			t.Fatalf("intakes %d, last date %s, want %s", len(a.Intakes), *a.LastDate, want)
		}
	}
	last("2026-12-02")

	future := map[string]any{"medication_id": kit[0].ID, "taken_at": now.AddDate(1, 0, 0)}
	c.do(http.MethodPost, path+"/intakes", future, http.StatusUnprocessableEntity, nil)
	c.do(http.MethodPost, "/attacks", map[string]any{"intensity": 5, "intakes": []any{future}}, http.StatusUnprocessableEntity, nil)
	c.do(http.MethodPatch, "/intakes/"+itoa(one.ID), map[string]any{"taken_at": now.Add(time.Hour)}, http.StatusUnprocessableEntity, nil)

	// Правка времени переносит день и вопрос «помогло?».
	c.do(http.MethodPatch, "/intakes/"+itoa(one.ID), map[string]any{"taken_at": now.AddDate(0, 0, -2)}, http.StatusOK, &one)
	last("2026-12-01")

	fires := func() (at time.Time) {
		t.Helper()

		if err := c.pool.QueryRow(t.Context(),
			"SELECT max(next_fire_at) FROM reminders WHERE user_id = $1 AND kind = 'med_followup' AND enabled", c.userID).Scan(&at); err != nil {
			t.Fatal(err)
		}

		return at
	}

	var fresh intakeJSON

	c.do(http.MethodPost, path+"/intakes", map[string]any{"medication_id": kit[0].ID}, http.StatusCreated, &fresh)
	c.do(http.MethodPatch, "/intakes/"+itoa(fresh.ID), map[string]any{"taken_at": now.Add(-30 * time.Minute)}, http.StatusOK, nil)

	if at := fires(); !at.Equal(now.Add(90 * time.Minute)) {
		t.Fatalf("followup at %s", at)
	}

	c.do(http.MethodDelete, "/intakes/"+itoa(fresh.ID), nil, http.StatusNoContent, nil)
	c.do(http.MethodDelete, "/intakes/"+itoa(one.ID), nil, http.StatusNoContent, nil)
	c.do(http.MethodDelete, "/intakes/"+itoa(one.ID), nil, http.StatusNotFound, nil)
	last("2026-11-30")
}

// Пока бот заблокирован, приложение показывает, что он не может писать.
func TestBlockedBot(t *testing.T) {
	c := newAPI(t, 910103, time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC))
	c.onboard()

	if _, err := c.pool.Exec(t.Context(), "UPDATE users SET bot_blocked_at = now() WHERE id = $1", c.userID); err != nil {
		t.Fatal(err)
	}

	var me meResponse

	c.do(http.MethodGet, "/me", nil, http.StatusOK, &me)

	if me.WriteAccess {
		t.Fatal("write_access while the bot is blocked")
	}

	c.do(http.MethodPatch, "/me", map[string]any{"write_access": true}, http.StatusOK, &me)

	if !me.WriteAccess {
		t.Fatal("write_access must return after requestWriteAccess")
	}
}
