package httpapi

import (
	"bytes"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
)

func TestStatsAndReport(t *testing.T) {
	now := time.Date(2026, 11, 29, 15, 40, 0, 0, time.UTC)
	c := newAPI(t, 910005, now)
	c.onboard(map[string]any{"name": "Суматриптан", "dose": "50 мг", "kind": "triptan"})
	_, _ = c.pool.Exec(t.Context(), "UPDATE users SET created_at = '2026-08-01' WHERE id = $1", c.userID)

	var (
		kit []medicationJSON
		trs []triggerJSON
	)

	c.do(http.MethodGet, "/medications", nil, http.StatusOK, &kit)
	c.do(http.MethodGet, "/triggers", nil, http.StatusOK, &trs)

	msk, _ := time.LoadLocation("Europe/Moscow")

	for i, day := range []int{3, 9, 16, 27} {
		start := time.Date(2026, 11, day, 16, 10, 0, 0, msk)

		var a attackJSON

		c.do(http.MethodPost, "/attacks", map[string]any{
			"intensity": 5 + i, "started_at": start, "duration_bucket": "4to72h",
			"zones": []map[string]any{{"id": "temple_l", "level": 2}}, "character": []string{"pulsating"},
			"trigger_ids": []int64{trs[0].ID},
			"intakes":     []map[string]any{{"medication_id": kit[0].ID, "taken_at": start.Add(20 * time.Minute)}},
		}, http.StatusCreated, &a)
		c.do(http.MethodPatch, "/intakes/"+itoa(a.Intakes[0].ID), map[string]any{"relief": "full"}, http.StatusOK, nil)
	}

	c.do(http.MethodPost, "/attacks", map[string]any{"intensity": 8, "started_at": time.Date(2026, 9, 10, 12, 0, 0, 0, msk)}, http.StatusCreated, nil)

	var st diary.Stats

	c.do(http.MethodGet, "/stats?period=1m", nil, http.StatusOK, &st)

	if st.PainDaysPerMonth != 4 || *st.AvgIntensity != 6.5 || st.PainDaysPerMonthPre == nil || *st.PainDaysPerMonthPre != 0 {
		t.Fatalf("1m: %+v", st)
	}

	if len(st.TopTriggers) != 1 || st.TopTriggers[0].Count != 4 || len(st.Effectiveness) != 1 || st.Effectiveness[0].Helped != 4 {
		t.Fatalf("1m triggers/effects: %+v %+v", st.TopTriggers, st.Effectiveness)
	}

	c.do(http.MethodGet, "/stats?period=3m", nil, http.StatusOK, &st)

	if st.PainDaysPerMonth != 1.7 || st.BarUnit != "week" {
		t.Fatalf("3m: %+v", st)
	}

	c.do(http.MethodGet, "/stats?period=2w", nil, http.StatusUnprocessableEntity, nil)

	// Отчёт: PDF уходит боту, повтор в течение 30 с — 429.
	c.do(http.MethodPost, "/reports/pdf", map[string]any{"period": "3m"}, http.StatusNoContent, nil)

	if len(c.reports.sent) != 1 || !bytes.HasPrefix(c.reports.sent[0][0].Data, []byte("%PDF-")) {
		t.Fatalf("report not sent: %d", len(c.reports.sent))
	}

	if dir := os.Getenv("REPORT_OUT"); dir != "" {
		_ = os.WriteFile(dir+"/report.pdf", c.reports.sent[0][0].Data, 0o600)
	}

	c.do(http.MethodPost, "/reports/pdf", map[string]any{"period": "3m"}, http.StatusTooManyRequests, nil)

	// Бот не может писать — 409, и лимит не тратится.
	c2 := newAPI(t, 910006, now)
	c2.onboard()
	c2.reports.blocked = true
	c2.do(http.MethodPost, "/reports/pdf", map[string]any{"period": "1m"}, http.StatusConflict, nil)
	c2.reports.blocked = false
	c2.do(http.MethodPost, "/reports/pdf", map[string]any{"period": "1m"}, http.StatusNoContent, nil)
}
