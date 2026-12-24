package report

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
)

// sampleReport — итоги за сентябрь — ноябрь: 10 ноября боль 9, 11 ноября без боли, остальное пусто.
func sampleReport() diary.Report {
	avg, perMonth, nine := 5.3, 9.7, 9
	r := diary.Report{
		Period: "3m", From: "2026-09-01", To: "2026-11-29", Days: 90, Filled: 71, PainDays: 29, PainDaysPerMonth: &perMonth,
		MedDays: 12, Attacks: 80, AvgIntensity: &avg,
		Months:      []diary.ReportMonth{{Month: "2026-09", PainDays: 9, MedDays: 3}, {Month: "2026-10"}, {Month: "2026-11", PainDays: 1}},
		Medicines:   []diary.ReportMed{{Medication: "Суматриптан 50 мг", Days: 3, Intakes: 4, Helped: 2, Partial: 1, Answered: 3}, {Medication: "Ибупрофен", Days: 1, Intakes: 1}},
		TopTriggers: []diary.TriggerCount{{Title: "Недосып", Count: 6}},
	}

	for day := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC); !day.After(time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)); day = day.AddDate(0, 0, 1) {
		d := diary.ReportDay{Date: day.Format(time.DateOnly), State: diary.DayUnknown}

		switch d.Date {
		case "2026-11-10":
			d.State, d.Intensity = diary.DayPainful, &nine
		case "2026-11-11":
			d.State = diary.DayFree
		}

		r.Calendar = append(r.Calendar, d)
	}

	return r
}

func TestBuild(t *testing.T) {
	pages := func(attacks int) int {
		d := Data{Name: "Артур", Tz: "Europe/Moscow", Generated: time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC), Report: sampleReport()}

		for i := range attacks {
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

		return strings.Count(string(pdf), "/Type /Page\n")
	}

	// Короткий список остаётся на первой странице, длинный начинается со второй.
	if n := pages(3); n != 1 {
		t.Errorf("3 приступа: страниц %d, want 1", n)
	}

	if n := pages(15); n != 2 {
		t.Errorf("15 приступов: страниц %d, want 2", n)
	}

	if n := pages(80); n < 3 {
		t.Errorf("80 приступов: страниц %d, want ≥ 3", n)
	}
}

func TestNumbers(t *testing.T) {
	r := sampleReport()

	n := Numbers(r)
	if n[0].Value != "29" || n[0].Label != "дней с болью" || n[0].Note != "в среднем 9,7 в месяц" || n[3].Value != "5,3" {
		t.Errorf("итоги: %+v", n)
	}

	if got := FillLine(r); got != "Заполнено 71 из 90 дней." {
		t.Error(got)
	}

	if got := FillLine(diary.Report{Days: 91, Filled: 70}); got != "Заполнено 70 из 91 дня." {
		t.Error(got)
	}

	meds := MedRows(r)
	if strings.Join(meds[0], "|") != "Суматриптан 50 мг|3|4|2|1|0" || meds[1][3] != "—" {
		t.Errorf("лекарства: %v", meds)
	}
}

func TestStripRows(t *testing.T) {
	rows := stripRows(sampleReport())
	if len(rows) != 3 || rows[0].Label != "Сентябрь" || rows[0].Totals != "боль 9, лекарства 3" {
		t.Fatalf("строки: %+v", rows)
	}

	nov := rows[2].Cells
	for i, want := range map[int]string{8: "no", 9: "p9", 10: "free", 29: "", 30: ""} {
		if nov[i].Class != want {
			t.Errorf("%d ноября: %q, want %q", i+1, nov[i].Class, want)
		}
	}
}

func TestCSV(t *testing.T) {
	got, err := CSV([]string{"Дата", "Заметка"}, [][]string{{"10.11.2026", "=1+1"}, {"11.11.2026", "после; кофе"}})
	if err != nil {
		t.Fatal(err)
	}

	if want := "\xef\xbb\xbfДата;Заметка\r\n10.11.2026;'=1+1\r\n11.11.2026;\"после; кофе\"\r\n"; string(got) != want {
		t.Errorf("got %q, want %q", got, want)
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
		Generated: time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC), Report: sampleReport(),
		Attacks: []Attack{{Date: "27.11.26", Start: "16:10", Duration: "5 ч", Intensity: 6, Zones: "левый висок"}},
		Prep: Prep{
			Midas:     &MidasScore{Score: 14, Date: time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)},
			MidasPrev: &MidasScore{Score: 21, Date: time.Date(2026, 8, 28, 0, 0, 0, 0, time.UTC)},
			VisitAt:   &visit,
			Questions: []string{"Можно ли суматриптан чаще 2 раз в неделю?", "<script>x</script>"},
		},
	}
}

func TestSectionsPrep(t *testing.T) {
	prep := prepSection(sampleData().Prep)

	joined := strings.Join(prep.Lines, "\n")
	for _, want := range []string{"Приём: 15 декабря 2026, 11:00", "MIDAS: 14 баллов (28 ноября 2026)", "прошлый результат: 21 балл"} {
		if !strings.Contains(joined, want) {
			t.Errorf("нет строки %q в %q", want, joined)
		}
	}

	if len(prep.Bullets) != 2 {
		t.Errorf("вопросов %d, want 2", len(prep.Bullets))
	}

	if !(Prep{}).Empty() {
		t.Error("пустой блок «К приёму» не выводится")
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
