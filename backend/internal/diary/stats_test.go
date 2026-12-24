package diary

import (
	"testing"
)

//go:fix inline
func TestPeriodWindow(t *testing.T) {
	tests := []struct {
		today, period             string
		curFrom, prevFrom, prevTo string
	}{
		{"2026-11-15", "1m", "2026-10-16", "2026-09-16", "2026-10-15"},
		{"2026-11-30", "1m", "2026-10-31", "2026-10-01", "2026-10-30"},
		{"2026-11-29", "3m", "2026-08-30", "2026-05-30", "2026-08-29"},
		{"2026-03-31", "1m", "2026-03-01", "2026-01-29", "2026-02-28"},
		{"2026-11-29", "1y", "2025-11-30", "2024-11-30", "2025-11-29"},
	}
	for _, tt := range tests {
		cur, prev, err := PeriodWindow(date(tt.today), tt.period)
		if err != nil {
			t.Fatal(err)
		}

		got := [3]string{cur[0].Format("2006-01-02"), prev[0].Format("2006-01-02"), prev[1].Format("2006-01-02")}
		if want := [3]string{tt.curFrom, tt.prevFrom, tt.prevTo}; got != want {
			t.Errorf("%s %s: got %v, want %v", tt.today, tt.period, got, want)
		}

		if !cur[1].Equal(date(tt.today)) {
			t.Errorf("cur end %s", cur[1])
		}
	}

	if _, _, err := PeriodWindow(date("2026-11-29"), "2w"); err == nil {
		t.Fatal("unknown period must fail")
	}
}

func TestComputeStats(t *testing.T) {
	in := StatsInput{
		Today: date("2026-11-30"),
		First: date("2026-08-01"),
		Attacks: []StatAttack{
			{Date: date("2026-11-03"), Last: date("2026-11-03"), Intensity: 3, Triggers: []string{"Стресс"}},
			{Date: date("2026-11-10"), Last: date("2026-11-10"), Intensity: 5, Triggers: []string{"Стресс", "Недосып"}},
			{Date: date("2026-11-10"), Last: date("2026-11-10"), Intensity: 4, Triggers: []string{"Стресс"}}, // второй приступ в тот же день
			{Date: date("2026-11-12"), Last: date("2026-11-12"), Intensity: 5, Triggers: nil},
			{Date: date("2026-11-20"), Last: date("2026-11-20"), Intensity: 6, Triggers: []string{"Недосып"}},
			{Date: date("2026-11-25"), Last: date("2026-11-25"), Intensity: 7, Triggers: []string{"Стресс"}},
			{Date: date("2026-11-28"), Last: date("2026-11-28"), Intensity: 4, Triggers: nil},
			{Date: date("2026-10-05"), Last: date("2026-10-05"), Intensity: 8, Triggers: []string{"Погода"}}, // прошлый период
		},
		Intakes: []StatIntake{
			{Date: date("2026-11-10"), Medication: "Ибупрофен 400 мг", Relief: new("full")},
			{Date: date("2026-11-12"), Medication: "Ибупрофен 400 мг", Relief: new("full")},
			{Date: date("2026-11-20"), Medication: "Ибупрофен 400 мг", Relief: new("partial")},
			{Date: date("2026-11-25"), Medication: "Ибупрофен 400 мг", Relief: new("full")},
			{Date: date("2026-11-28"), Medication: "Суматриптан 50 мг", Relief: nil}, // без ответа не считаем
		},
	}

	s, err := ComputeStats(in, "1m")
	if err != nil {
		t.Fatal(err)
	}

	if s.PainDaysPerMonth != 6 || *s.AvgIntensity != 5 {
		t.Fatalf("kpi: %v %v", s.PainDaysPerMonth, *s.AvgIntensity)
	}

	if s.PainDaysPerMonthPre == nil || *s.PainDaysPerMonthPre != 1 || *s.AvgIntensityPrev != 8 {
		t.Fatalf("prev: %v %v", s.PainDaysPerMonthPre, s.AvgIntensityPrev)
	}

	if len(s.TopTriggers) != 2 || s.TopTriggers[0] != (TriggerCount{"Стресс", 4}) || s.TopTriggers[1] != (TriggerCount{"Недосып", 2}) {
		t.Fatalf("triggers: %+v", s.TopTriggers)
	}

	if len(s.Effectiveness) != 1 || s.Effectiveness[0] != (Effect{Medication: "Ибупрофен 400 мг", Helped: 3, Partial: 1, Total: 4}) {
		t.Fatalf("effects: %+v", s.Effectiveness)
	}

	if s.BarUnit != "week" || s.Bars[0].Start != "2026-10-26" || s.Bars[len(s.Bars)-1].Start != "2026-11-30" {
		t.Fatalf("bars: %+v", s.Bars)
	}

	if s.Cycle != nil {
		t.Fatalf("cycle must be nil while tracking is off: %+v", s.Cycle)
	}

	withCycle := in
	withCycle.TrackCycle = true
	withCycle.CycleStarts = []Date{date("2026-11-10")}

	if c, _ := ComputeStats(withCycle, "1m"); c.Cycle == nil || *c.Cycle != (CycleShare{InWindow: 3, Attacks: 7, Starts: 1}) {
		t.Fatalf("cycle: %+v", c.Cycle)
	}

	year, _ := ComputeStats(in, "1y")
	if year.BarUnit != "month" || len(year.Bars) != 12 || year.Bars[11].Label != "нояб" {
		t.Fatalf("year bars: %d %+v", len(year.Bars), year.Bars)
	}

	// Дневник моложе прошлого периода — сравнения нет.
	in.First = date("2026-11-01")
	if s, _ := ComputeStats(in, "1m"); s.PainDaysPerMonthPre != nil {
		t.Fatal("no comparison for a new diary")
	}
}

func TestChronic(t *testing.T) {
	pain := map[Date]int{}

	for _, m := range []string{"2026-08", "2026-09", "2026-10"} {
		for d := 1; d <= 15; d++ {
			pain[date(m+"-"+pad(d))] = 5
		}
	}

	if !chronic(pain, date("2026-11-29")) {
		t.Fatal("3 months of 15 days must trigger the hint")
	}

	delete(pain, date("2026-09-01"))

	if chronic(pain, date("2026-11-29")) {
		t.Fatal("14 days in September must not trigger the hint")
	}
}

func pad(d int) string {
	if d < 10 {
		return "0" + string(rune('0'+d))
	}

	return string(rune('0'+d/10)) + string(rune('0'+d%10))
}

// Среднее делится только на срок дневника; приступ на несколько дней — несколько дней боли.
func TestStatsAverageAndSpans(t *testing.T) {
	today := date("2026-11-30")
	attack := func(first, last string) StatAttack {
		return StatAttack{Date: date(first), Last: date(last), Intensity: 5, Triggers: []string{"Стресс"}}
	}

	tests := []struct {
		name     string
		first    string
		period   string
		attacks  []StatAttack
		want     float64
		covered  int
		averaged bool
	}{
		{"две недели, год", "2026-11-17", "1y", []StatAttack{attack("2026-11-18", "2026-11-23")}, 6, 14, false},
		{"первый день", "2026-11-30", "1m", []StatAttack{attack("2026-11-30", "2026-11-30")}, 1, 1, false},
		{"46 дней, три месяца", "2026-10-16", "3m", []StatAttack{attack("2026-10-20", "2026-10-24"), attack("2026-11-01", "2026-11-04")}, 6, 46, true},
		{"три дня подряд", "2026-01-01", "1m", []StatAttack{attack("2026-11-10", "2026-11-12")}, 3, 31, true},
		{"начался до периода", "2026-01-01", "1m", []StatAttack{attack("2026-10-29", "2026-11-01")}, 2, 31, true},
		{"идёт: не дальше сегодня", "2026-01-01", "1m", []StatAttack{attack("2026-11-29", "2026-12-02")}, 2, 31, true},
	}
	for _, tt := range tests {
		s, err := ComputeStats(StatsInput{Today: today, First: date(tt.first), Attacks: tt.attacks}, tt.period)
		if err != nil {
			t.Fatal(err)
		}

		if s.PainDaysPerMonth != tt.want || s.CoveredDays != tt.covered || s.Averaged != tt.averaged {
			t.Errorf("%s: %v за %d дн., averaged %v; want %v, %d, %v",
				tt.name, s.PainDaysPerMonth, s.CoveredDays, s.Averaged, tt.want, tt.covered, tt.averaged)
		}
	}
}
