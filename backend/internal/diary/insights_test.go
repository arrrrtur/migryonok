package diary

import (
	"testing"
	"time"
)

// freeDays — ответы «не болела» на каждый день [from, to].
func freeDays(from, to string) []DayLog {
	var out []DayLog
	for d := date(from); !d.After(date(to)); d = d.AddDate(0, 0, 1) {
		out = append(out, DayLog{Date: d})
	}

	return out
}

func attacksOn(days ...string) []StatAttack {
	out := make([]StatAttack, 0, len(days))
	for _, d := range days {
		out = append(out, StatAttack{Date: date(d), Last: date(d), Intensity: 5})
	}

	return out
}

func TestComparison(t *testing.T) {
	type want struct {
		curFrom, curTo, prevFrom, prevTo string
		cur, prev                        int
		reliable                         bool
	}

	tests := []struct {
		name, today, first string
		logs               []DayLog
		attacks            []StatAttack
		want               *want
	}{
		{
			"стало реже", "2026-12-24", "2026-10-01", freeDays("2026-11-01", "2026-12-24"),
			attacksOn("2026-12-02", "2026-12-24", "2026-11-01", "2026-11-05", "2026-11-24", "2026-11-25"),
			&want{"2026-12-01", "2026-12-24", "2026-11-01", "2026-11-24", 2, 3, true},
		},
		{
			"мало записей в этом месяце", "2026-12-24", "2026-10-01", freeDays("2026-11-01", "2026-12-09"), nil,
			&want{"2026-12-01", "2026-12-24", "2026-11-01", "2026-11-24", 0, 0, false},
		},
		{
			"ровно две трети", "2026-12-24", "2026-10-01", freeDays("2026-11-01", "2026-12-16"), nil,
			&want{"2026-12-01", "2026-12-24", "2026-11-01", "2026-11-24", 0, 0, true},
		},
		{
			"в прошлом месяце нет такого числа", "2027-03-31", "2026-10-01", nil, nil,
			&want{"2027-03-01", "2027-03-31", "2027-02-01", "2027-02-28", 0, 0, false},
		},
		{
			"начало месяца: два полных", "2026-12-06", "2026-10-01", freeDays("2026-10-01", "2026-12-06"),
			attacksOn("2026-12-01", "2026-11-30", "2026-10-31"),
			&want{"2026-11-01", "2026-11-30", "2026-10-01", "2026-10-31", 1, 1, true},
		},
		{
			"с 7-го числа — текущий", "2026-12-07", "2026-10-01", nil, nil,
			&want{"2026-12-01", "2026-12-07", "2026-11-01", "2026-11-07", 0, 0, false},
		},
		{"январь", "2027-01-10", "2026-12-01", nil, nil, &want{"2027-01-01", "2027-01-10", "2026-12-01", "2026-12-10", 0, 0, false}},
		{"дневник начат в прошлом месяце", "2026-12-24", "2026-11-02", nil, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := ComputeInsights(StatsInput{Today: date(tt.today), First: date(tt.first), Logs: tt.logs, Attacks: tt.attacks}).Comparison
			if (c == nil) != (tt.want == nil) {
				t.Fatalf("comparison = %+v, want %+v", c, tt.want)
			}

			if c == nil {
				return
			}

			got := want{c.Cur.From, c.Cur.To, c.Prev.From, c.Prev.To, c.Cur.PainDays, c.Prev.PainDays, c.Reliable}
			if got != *tt.want {
				t.Errorf("got %+v, want %+v", got, *tt.want)
			}
		})
	}
}

func TestFilled(t *testing.T) {
	d := Days{Logs: freeDays("2026-12-01", "2026-12-20"), Pains: []DayPain{{Date: date("2026-12-22"), Intensity: 4}}}

	tests := []struct {
		name, from, to, first, today string
		want                         Fill
	}{
		{"сегодня без записи не пропуск", "2026-12-01", "2026-12-31", "2026-01-01", "2026-12-24", Fill{Days: 23, Filled: 21}},
		{"сегодня заполнено", "2026-12-01", "2026-12-31", "2026-01-01", "2026-12-22", Fill{Days: 22, Filled: 21}},
		{"дневник с середины месяца", "2026-12-01", "2026-12-31", "2026-12-15", "2026-12-24", Fill{Days: 9, Filled: 7}},
		{"первый день", "2026-12-01", "2026-12-31", "2026-12-24", "2026-12-24", Fill{}},
		{"будущий месяц", "2027-01-01", "2027-01-31", "2026-01-01", "2026-12-24", Fill{}},
	}
	for _, tt := range tests {
		if got := d.Filled(date(tt.from), date(tt.to), date(tt.first), date(tt.today)); got != tt.want {
			t.Errorf("%s: got %+v, want %+v", tt.name, got, tt.want)
		}
	}
}

func TestInsightsMonths(t *testing.T) {
	attack := func(day string, hour int, d *time.Duration) StatAttack {
		return StatAttack{Date: date(day), Last: date(day), Intensity: 6, Hour: hour, Duration: d}
	}
	in := StatsInput{
		Today: date("2026-12-24"), First: date("2026-10-05"),
		Attacks: []StatAttack{
			attack("2026-12-02", 4, new(3*time.Hour)), attack("2026-12-10", 5, new(5*time.Hour)), attack("2026-12-20", 12, nil),
			attack("2026-11-03", 17, nil), attack("2026-11-04", 23, nil), attack("2026-10-06", 11, new(90*time.Minute)),
		},
		Intakes: []StatIntake{
			{Date: date("2026-12-02"), Medication: "Ибупрофен", Kind: "nsaid"},
			{Date: date("2026-12-02"), Medication: "Ибупрофен", Kind: "nsaid"},
			{Date: date("2026-12-03"), Medication: "Магний", Kind: MedKindPreventive},
		},
	}
	s := ComputeInsights(in)

	if len(s.Months) != 3 || s.Months[0].Month != "2026-10" || s.Months[2].Month != "2026-12" {
		t.Fatalf("months: %+v", s.Months)
	}

	if s.Months[0].Full || !s.Months[1].Full || s.Months[2].Full {
		t.Errorf("full: %+v", s.Months)
	}

	dec := s.Months[2]
	if dec.PainDays != 3 || dec.MedDays != 1 || dec.Attacks != 3 || dec.AvgDurationMin == nil || *dec.AvgDurationMin != 240 {
		t.Errorf("december: %+v", dec)
	}

	if s.Months[1].AvgDurationMin != nil {
		t.Errorf("november has no known duration: %d", *s.Months[1].AvgDurationMin)
	}

	if want := (DayParts{Morning: 2, Day: 1, Evening: 1, Night: 2}); s.DayParts != want || s.Attacks != 6 {
		t.Errorf("parts: %+v of %d", s.DayParts, s.Attacks)
	}

	// Год и больше: на графике 12 месяцев.
	in.First = date("2024-01-01")
	if n := len(ComputeInsights(in).Months); n != 12 {
		t.Errorf("months: %d", n)
	}
}
