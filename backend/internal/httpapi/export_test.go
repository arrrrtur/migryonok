package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestConsent(t *testing.T) {
	c := newAPI(t, 910050, time.Date(2026, 11, 29, 18, 0, 0, 0, time.UTC))

	var me meResponse

	c.do(http.MethodGet, "/me", nil, http.StatusOK, &me)

	if !me.ConsentNeeded {
		t.Error("новый пользователь: согласия ещё нет")
	}

	// Приложение, открытое до появления согласия, версии не присылает.
	in := map[string]any{"tz": "Europe/Moscow"}
	c.do(http.MethodPost, "/onboarding", in, http.StatusOK, &me)

	if !me.ConsentNeeded || !me.Onboarded {
		t.Errorf("онбординг без согласия: %+v", me)
	}

	for _, v := range []int{0, -1, consentVersion + 1} {
		c.do(http.MethodPut, "/me/consent", map[string]any{"version": v}, http.StatusUnprocessableEntity, nil)
	}

	in["consent_version"] = consentVersion + 1
	c.do(http.MethodPost, "/onboarding", in, http.StatusUnprocessableEntity, nil)

	c.do(http.MethodPut, "/me/consent", map[string]any{"version": consentVersion}, http.StatusOK, &me)

	if me.ConsentNeeded {
		t.Error("согласие не сохранилось")
	}

	c.do(http.MethodDelete, "/me", nil, http.StatusNoContent, nil)
	c.do(http.MethodGet, "/me", nil, http.StatusOK, &me)

	if !me.ConsentNeeded {
		t.Error("после удаления данных согласие спрашиваем заново")
	}

	in["consent_version"] = consentVersion
	c.do(http.MethodPost, "/onboarding", in, http.StatusOK, &me)

	if me.ConsentNeeded {
		t.Error("согласие из онбординга не сохранилось")
	}
}

func TestExport(t *testing.T) {
	now := time.Date(2026, 11, 29, 18, 0, 0, 0, time.UTC)
	other := newAPI(t, 910052, now)
	other.onboard()
	other.do(http.MethodPost, "/triggers", map[string]any{"title": "Чужой триггер"}, http.StatusOK, nil)

	c := newAPI(t, 910051, now)
	c.onboard()

	var med medicationJSON

	c.do(http.MethodPost, "/medications", map[string]any{"name": "Ибупрофен", "kind": "nsaid"}, http.StatusOK, &med)
	c.do(http.MethodPost, "/attacks", map[string]any{
		"started_at": "2024-10-05T12:00:00Z", "ended_at": "2024-10-05T15:00:00Z", "intensity": 7, "note": "Давняя запись",
	}, http.StatusCreated, nil)
	c.do(http.MethodPost, "/intakes", map[string]any{"medication_id": med.ID, "taken_at": "2024-09-30T12:00:00Z"}, http.StatusCreated, nil)
	c.do(http.MethodPost, "/doctor-link", nil, http.StatusCreated, nil)
	c.do(http.MethodPost, "/export", nil, http.StatusNoContent, nil)
	c.do(http.MethodPost, "/export", nil, http.StatusTooManyRequests, nil)

	files := c.reports.sent[0]
	if len(files) != 4 {
		t.Fatalf("файлов: %d", len(files))
	}

	for i, want := range []string{"05.10.2024;15:00;05.10.2024;18:00;3,0;7", "30.09.2024;15:00;Ибупрофен", "30.09.2024;нет записи;;да"} {
		if !strings.Contains(string(files[i].Data), want) {
			t.Errorf("%s: нет строки %q:\n%.900s", files[i].Name, want, files[i].Data)
		}
	}

	full := string(files[3].Data)

	for _, want := range []string{"Давняя запись", "Ибупрофен", `"doctor_links": [`} {
		if !strings.Contains(full, want) {
			t.Errorf("в полном файле нет %q", want)
		}
	}

	for _, secret := range []string{"Чужой триггер", "token_salt", "token_hash", "910052"} {
		if strings.Contains(full, secret) {
			t.Errorf("в полном файле лишнее: %q", secret)
		}
	}
}

// Каждая таблица, строки которой удаляются вместе с пользователем, есть и в выгрузке.
func TestExportCoversEveryTable(t *testing.T) {
	c := newAPI(t, 910053, time.Date(2026, 11, 29, 18, 0, 0, 0, time.UTC))
	c.onboard()
	c.do(http.MethodPost, "/export", nil, http.StatusNoContent, nil)

	var full map[string]any
	if err := json.Unmarshal(c.reports.sent[0][3].Data, &full); err != nil {
		t.Fatal(err)
	}

	rows, err := c.pool.Query(context.Background(), `
		WITH RECURSIVE own AS (
			SELECT 'users'::regclass::oid AS id
			UNION
			SELECT f.conrelid FROM pg_constraint f JOIN own ON f.confrelid = own.id
			WHERE f.contype = 'f' AND f.confdeltype = 'c'
		)
		SELECT id::regclass::text FROM own`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	n := 0

	for rows.Next() {
		var table string
		if err := rows.Scan(&table); err != nil {
			t.Fatal(err)
		}

		if _, ok := full[table]; !ok {
			t.Errorf("таблицы %s нет в выгрузке", table)
		}

		n++
	}

	if err := rows.Err(); err != nil || n < 10 {
		t.Fatalf("таблиц: %d, ошибка: %v", n, err)
	}
}
