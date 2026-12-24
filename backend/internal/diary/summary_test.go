package diary

import (
	"testing"
	"time"
)

func date(s string) Date {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}

	return d
}

// Данные макета: 10 приступов в ноябре 2026 и 7 дней с таблетками.
func mockupNovember() Days {
	pains := map[string]int{
		"2026-11-03": 6, "2026-11-04": 3, "2026-11-09": 7, "2026-11-12": 4, "2026-11-16": 8,
		"2026-11-17": 5, "2026-11-21": 3, "2026-11-24": 6, "2026-11-27": 7, "2026-11-28": 4,
	}
	pills := map[string]string{
		"2026-11-03": "nsaid", "2026-11-09": "triptan", "2026-11-12": "nsaid", "2026-11-16": "triptan",
		"2026-11-24": "nsaid", "2026-11-27": "triptan", "2026-11-28": "analgesic",
	}

	var d Days
	for k, v := range pains {
		d.Pains = append(d.Pains, DayPain{Date: date(k), Intensity: v})
	}

	for k, v := range pills {
		d.Intakes = append(d.Intakes, DayIntake{Date: date(k), Kind: v})
	}
	// Второй приём в тот же день и профилактика не добавляют дней.
	d.Intakes = append(d.Intakes, DayIntake{Date: date("2026-11-03"), Kind: "nsaid"},
		DayIntake{Date: date("2026-11-05"), Kind: "preventive"})

	return d
}

func TestSummarizeMockup(t *testing.T) {
	s := Summarize(mockupNovember(), date("2026-11-01"), date("2026-11-30"))

	if s.PainDays != 10 || s.AvgIntensity == nil || *s.AvgIntensity != 5.3 || s.MedDays != 7 {
		t.Fatalf("summary: %+v avg=%v", s, s.AvgIntensity)
	}

	if s.Warning == nil || *s.Warning != (PillWarning{Kind: "triptan", Days: 7, Limit: 10}) {
		t.Fatalf("warning: %+v", s.Warning)
	}
}

func TestStreaks(t *testing.T) {
	d := mockupNovember()
	// Отметки «без боли»: 5–8, 13 и 29 ноября; 10–11 — без данных.
	for _, day := range []string{"2026-11-05", "2026-11-06", "2026-11-07", "2026-11-08", "2026-11-13", "2026-11-29"} {
		d.Logs = append(d.Logs, DayLog{Date: date(day)})
	}

	pain, free := d.PainByDay(), d.PainFreeDays()

	tests := []struct {
		name       string
		today      string
		streak     int
		bestStreak int
	}{
		{"вчера была боль", "2026-11-29", 1, 4},
		{"сегодня боль", "2026-11-28", 0, 4},
		{"четыре отметки подряд", "2026-11-08", 4, 4},
		{"сегодня ещё нет ответа", "2026-11-30", 1, 4},
		{"сегодня боль после серии", "2026-11-09", 0, 4},
		{"вчера без данных", "2026-11-11", 0, 4},
		{"нет данных вообще", "2026-10-20", 0, 0},
	}
	for _, tt := range tests {
		today := date(tt.today)
		if got := Streak(free, pain, today); got != tt.streak {
			t.Errorf("%s: streak = %d, want %d", tt.name, got, tt.streak)
		}

		if got := BestStreak(free, today); got != tt.bestStreak {
			t.Errorf("%s: best = %d, want %d", tt.name, got, tt.bestStreak)
		}
	}
}

func TestWeek(t *testing.T) {
	w := Week(mockupNovember().PainByDay(), map[Date]bool{date("2026-11-25"): true}, date("2026-11-29"))
	if len(w) != 7 || w[0].Date != "2026-11-23" || w[6].Date != "2026-11-29" {
		t.Fatalf("week bounds: %+v", w)
	}

	if !w[2].PainFree || w[3].PainFree {
		t.Errorf("pain free: %+v", w)
	}

	got := make([]int, 7)

	for i, d := range w {
		if d.MaxIntensity != nil {
			got[i] = *d.MaxIntensity
		}
	}

	if want := []int{0, 6, 0, 0, 7, 4, 0}; !equal(got, want) {
		t.Fatalf("week = %v, want %v", got, want)
	}
}

func equal(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}

func TestWarnPills(t *testing.T) {
	tests := []struct {
		days    int
		triptan bool
		want    *PillWarning
	}{
		{6, true, nil},
		{7, true, &PillWarning{"triptan", 7, 10}},
		{7, false, nil},
		{8, false, &PillWarning{"analgesic", 8, 15}},
		{10, false, &PillWarning{"analgesic", 10, 15}},
	}
	for _, tt := range tests {
		got := WarnPills(tt.days, tt.triptan)
		if (got == nil) != (tt.want == nil) || got != nil && *got != *tt.want {
			t.Errorf("WarnPills(%d, %v) = %+v, want %+v", tt.days, tt.triptan, got, tt.want)
		}
	}
}

func TestDayLogs(t *testing.T) {
	d := Days{
		Pains: []DayPain{{date("2026-11-10"), 5}},
		Logs: []DayLog{
			{Date: date("2026-11-10"), HadHeadache: false}, // приступ важнее ответа «не болела»
			{Date: date("2026-11-11"), HadHeadache: true},  // «болела» без приступа — день с болью
			{Date: date("2026-11-12"), HadHeadache: false},
		},
	}
	pain := d.PainByDay()

	if len(pain) != 2 || pain[date("2026-11-11")] != -1 {
		t.Fatalf("pain: %v", pain)
	}

	free := d.PainFreeDays()
	if len(free) != 1 || !free[date("2026-11-12")] {
		t.Fatalf("free: %v", free)
	}

	s := Summarize(d, date("2026-11-01"), date("2026-11-30"))
	if s.PainDays != 2 || *s.AvgIntensity != 5 {
		t.Fatalf("summary with logs: %+v", s)
	}
}
