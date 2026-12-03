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

func sampleData() Data {
	visit := time.Date(2026, 12, 15, 11, 0, 0, 0, time.UTC)

	return Data{
		Name: "Анна <b>", Tz: "Europe/Moscow",
		From: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC),
		Generated: time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC),
		Attacks:   []Attack{{Date: "27.11.26", Start: "16:10", Duration: "5 ч", Intensity: 6, Zones: "левый висок"}},
		Prep: Prep{
			Midas:     &MidasScore{Score: 14, Date: time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)},
			MidasPrev: &MidasScore{Score: 21, Date: time.Date(2026, 8, 28, 0, 0, 0, 0, time.UTC)},
			VisitAt:   &visit,
			Questions: []string{"Можно ли суматриптан чаще 2 раз в неделю?", "<script>x</script>"},
		},
	}
}

func TestSectionsPrep(t *testing.T) {
	var prep *Section

	for _, s := range Sections(sampleData()) {
		if s.Title == "К приёму" {
			prep = &s
		}
	}

	if prep == nil {
		t.Fatal("нет блока «К приёму»")
	}

	joined := strings.Join(prep.Lines, "\n")
	for _, want := range []string{"Приём: 15 декабря 2026, 11:00", "MIDAS: 14 баллов (28 ноября 2026)", "прошлый результат: 21 балл"} {
		if !strings.Contains(joined, want) {
			t.Errorf("нет строки %q в %q", want, joined)
		}
	}

	if len(prep.Bullets) != 2 {
		t.Errorf("вопросов %d, want 2", len(prep.Bullets))
	}

	for _, s := range Sections(Data{}) {
		if s.Title == "К приёму" {
			t.Error("пустой блок «К приёму» не выводится")
		}
	}
}

func TestPoints(t *testing.T) {
	for n, want := range map[int]string{0: "0 баллов", 1: "1 балл", 3: "3 балла", 11: "11 баллов", 14: "14 баллов", 21: "21 балл", 102: "102 балла"} {
		if got := Points(n); got != want {
			t.Errorf("%d: got %q, want %q", n, got, want)
		}
	}
}

func TestHTML(t *testing.T) {
	page, err := HTML(Page{Data: sampleData(), PDFHref: "abc/pdf", ExpiresAt: time.Date(2026, 12, 10, 21, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}

	s := string(page)
	for _, want := range []string{"К приёму", "MIDAS: 14 баллов", "Можно ли суматриптан", "Ссылка действует до 10 декабря 2026, 21:00", `href="abc/pdf"`, "не ставит диагнозов", "<td>левый висок</td>"} {
		if !strings.Contains(s, want) {
			t.Errorf("нет %q на странице", want)
		}
	}

	if strings.Contains(s, "<script>") || strings.Contains(s, "Анна <b>") {
		t.Error("пользовательский текст должен экранироваться")
	}

	if pdf, err := Build(sampleData()); err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatalf("pdf: %v", err)
	}
}
