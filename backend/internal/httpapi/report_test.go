package httpapi

import (
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestReport(t *testing.T) {
	now := time.Date(2026, 11, 29, 18, 0, 0, 0, time.UTC)
	c := newAPI(t, 910040, now)
	c.onboard()

	msk := loadLocation("Europe/Moscow")

	var kit []medicationJSON

	c.do(http.MethodPost, "/medications", map[string]any{"name": "Суматриптан", "dose": "50 мг", "kind": "triptan"}, http.StatusOK, nil)
	c.do(http.MethodGet, "/medications", nil, http.StatusOK, &kit)

	med := kit[len(kit)-1]

	for d := 2; d <= 8; d++ {
		start := time.Date(2026, 11, d, 16, 10, 0, 0, msk)
		c.do(http.MethodPost, "/attacks", map[string]any{
			"intensity": d, "started_at": start, "ended_at": start.Add(90 * time.Minute), "note": "=СУММ(1)", "symptoms": []string{"nausea"},
			"intakes": []map[string]any{{"medication_id": med.ID, "taken_at": start.Add(20 * time.Minute)}},
		}, http.StatusCreated, nil)
	}

	c.do(http.MethodPut, "/days/2026-11-10/pain-free", nil, http.StatusNoContent, nil)
	c.do(http.MethodPost, "/visit/questions", map[string]any{"text": "Вопрос"}, http.StatusCreated, nil)

	var r reportJSON

	c.do(http.MethodGet, "/report?period=3m", nil, http.StatusOK, &r)

	if r.PainDays != 7 || r.MedDays != 7 || r.Attacks != 7 || r.Filled != 8 || r.From != "2026-11-02" {
		t.Errorf("итоги: %+v", r.Report)
	}

	if len(r.RecentAttacks) != 5 || r.RecentAttacks[0].LocalDate != "2026-11-08" || len(r.Prep.Questions) != 1 || r.Prep.Midas != nil {
		t.Errorf("последние приступы и подготовка: %d, %+v", len(r.RecentAttacks), r.Prep)
	}

	if len(r.Medicines) != 1 || r.Medicines[0].Medication != "Суматриптан 50 мг" || r.Medicines[0].Days != 7 {
		t.Errorf("лекарства: %+v", r.Medicines)
	}

	c.do(http.MethodGet, "/report?period=2w", nil, http.StatusUnprocessableEntity, nil)

	// PDF не мешает сразу отправить таблицы, а повтор таблиц — 429.
	c.do(http.MethodPost, "/reports/pdf", map[string]any{"period": "1y"}, http.StatusNoContent, nil)
	c.do(http.MethodPost, "/reports/csv", map[string]any{"period": "1y"}, http.StatusNoContent, nil)
	c.do(http.MethodPost, "/reports/csv", map[string]any{"period": "1y"}, http.StatusTooManyRequests, nil)

	files := c.reports.sent[1]
	if len(files) != 3 {
		t.Fatalf("таблиц: %d", len(files))
	}

	if dir := os.Getenv("REPORT_OUT"); dir != "" {
		for _, f := range files {
			_ = os.WriteFile(dir+"/"+f.Name, f.Data, 0o600)
		}
	}

	for i, want := range []string{
		"02.11.2026;16:10;02.11.2026;17:40;1,5;2;16:10 2;;;тошнота;;;Суматриптан 50 мг;'=СУММ(1);Europe/Moscow",
		"02.11.2026;16:30;Суматриптан;50 мг;1;нет;;02.11.2026 16:10;Europe/Moscow",
		"10.11.2026;без боли;;нет;;",
	} {
		if !strings.Contains(string(files[i].Data), want) {
			t.Errorf("%s: нет строки %q:\n%s", files[i].Name, want, files[i].Data)
		}
	}

	if !strings.Contains(string(files[2].Data), "11.11.2026;нет записи;;нет;;") {
		t.Error("день без записи отличается от дня без боли")
	}
}

// Порог шкалы на главной — по принятым лекарствам, пока их нет — по аптечке.
func TestPillLimitScale(t *testing.T) {
	c := newAPI(t, 910041, time.Date(2026, 11, 29, 18, 0, 0, 0, time.UTC))
	c.onboard()

	add := func(name, kind string) int64 {
		var m medicationJSON

		c.do(http.MethodPost, "/medications", map[string]any{"name": name, "kind": kind}, http.StatusOK, &m)

		return m.ID
	}
	limit := func(want int, what string) {
		t.Helper()

		var d todayResponse

		c.do(http.MethodGet, "/today", nil, http.StatusOK, &d)

		if d.PillDays.Limit != want {
			t.Errorf("%s: порог %d, want %d", what, d.PillDays.Limit, want)
		}
	}

	nsaid, triptan := add("Ибупрофен", "nsaid"), add("Суматриптан", "triptan")

	limit(10, "приёмов нет, триптан в аптечке")
	c.do(http.MethodPost, "/intakes", map[string]any{"medication_id": nsaid}, http.StatusCreated, nil)
	limit(15, "принят только ибупрофен")
	c.do(http.MethodPost, "/intakes", map[string]any{"medication_id": triptan}, http.StatusCreated, nil)
	limit(10, "принят триптан")
}
