package diary

import "testing"

func dates(ss ...string) []Date {
	out := make([]Date, 0, len(ss))
	for _, s := range ss {
		out = append(out, date(s))
	}

	return out
}

func TestInCycleWindow(t *testing.T) {
	starts := dates("2026-11-10")

	tests := []struct {
		day  string
		want bool
	}{
		{"2026-11-07", false}, // −3
		{"2026-11-08", true},  // −2
		{"2026-11-10", true},  // 0
		{"2026-11-13", true},  // +3
		{"2026-11-14", false}, // +4
	}
	for _, tt := range tests {
		if got := InCycleWindow(date(tt.day), starts); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.day, got, tt.want)
		}
	}

	if InCycleWindow(date("2026-11-10"), nil) {
		t.Error("без отметок окна нет")
	}
}

func TestCycleAttacks(t *testing.T) {
	nov1, nov30 := date("2026-11-01"), date("2026-11-30")

	tests := []struct {
		name    string
		attacks []Date
		starts  []Date
		want    CycleShare
	}{
		{
			name:    "ноябрь из макета",
			attacks: dates("2026-11-03", "2026-11-09", "2026-11-10", "2026-11-17", "2026-11-22", "2026-11-26"),
			starts:  dates("2026-11-08"),
			want:    CycleShare{InWindow: 2, Attacks: 6, Starts: 1},
		},
		{
			name:    "границы окна",
			attacks: dates("2026-11-08", "2026-11-13", "2026-11-14"),
			starts:  dates("2026-11-10"),
			want:    CycleShare{InWindow: 2, Attacks: 3, Starts: 1},
		},
		{
			name:    "отметка до начала периода",
			attacks: dates("2026-11-02"),
			starts:  dates("2026-10-30"),
			want:    CycleShare{InWindow: 1, Attacks: 1, Starts: 1},
		},
		{
			name:    "отметка после конца периода",
			attacks: dates("2026-11-29"),
			starts:  dates("2026-12-01"),
			want:    CycleShare{InWindow: 1, Attacks: 1, Starts: 1},
		},
		{
			name:    "далёкие отметки не считаются",
			attacks: dates("2026-11-15"),
			starts:  dates("2026-10-28", "2026-12-03"),
			want:    CycleShare{InWindow: 0, Attacks: 1, Starts: 0},
		},
		{
			name:    "два окна — приступ один раз",
			attacks: dates("2026-11-12", "2026-11-12"),
			starts:  dates("2026-11-10", "2026-11-13"),
			want:    CycleShare{InWindow: 2, Attacks: 2, Starts: 2},
		},
		{
			name:    "приступы вне периода не считаются",
			attacks: dates("2026-10-31", "2026-11-01"),
			starts:  dates("2026-11-01"),
			want:    CycleShare{InWindow: 1, Attacks: 1, Starts: 1},
		},
		{
			name:    "нет отметок",
			attacks: dates("2026-11-05"),
			want:    CycleShare{Attacks: 1},
		},
	}
	for _, tt := range tests {
		if got := CycleAttacks(tt.attacks, tt.starts, nov1, nov30); got != tt.want {
			t.Errorf("%s: got %+v, want %+v", tt.name, got, tt.want)
		}
	}
}
