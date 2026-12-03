package report

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
)

func TestBuild(t *testing.T) {
	avg := 5.3
	d := Data{
		Name: "Артур", Tz: "Europe/Moscow",
		From: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC),
		Generated: time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC),
		Stats: diary.Stats{
			PainDaysPerMonth: 9.7, AvgIntensity: &avg,
			TopTriggers:   []diary.TriggerCount{{Title: "Недосып", Count: 6}},
			Effectiveness: []diary.Effect{{Medication: "Суматриптан 50 мг", Helped: 3, Total: 3}},
		},
		PillDays: []MonthDays{{Month: "Ноябрь 2026", Days: 7}},
	}

	// Много строк — таблица переносится на следующие страницы.
	for i := range 80 {
		d.Attacks = append(d.Attacks, Attack{
			Date: "27.11.2026", Start: "16:10", Duration: "5 ч 20 мин", Intensity: i % 11,
			Zones: "Левый висок (сильнее всего), лоб слева", Character: "пульсирующая",
			Triggers: "Недосып, экран", Meds: "Суматриптан 50 мг ×1 — помог",
		})
	}

	pdf, err := Build(d)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatal("not a PDF")
	}

	if n := strings.Count(string(pdf), "/Type /Page\n"); n < 2 {
		t.Fatalf("pages: %d, want ≥ 2", n)
	}
}

func TestZoneNamesCoverAllZones(t *testing.T) {
	for _, id := range diary.ZoneIDs {
		if ZoneNames[id] == "" {
			t.Errorf("нет подписи для зоны %q", id)
		}
	}

	if len(ZoneNames) != len(diary.ZoneIDs) {
		t.Errorf("подписей %d, зон %d", len(ZoneNames), len(diary.ZoneIDs))
	}
}
