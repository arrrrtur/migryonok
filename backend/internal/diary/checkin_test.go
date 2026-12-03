package diary

import "testing"

func TestMissedRange(t *testing.T) {
	asked := date("2026-12-01")
	early := date("2026-11-20")

	tests := []struct {
		name       string
		known      []string
		today      string
		registered string
		asked      *Date
		from, to   string
		ok         bool
	}{
		{"4 пустых дня, как в макете", []string{"2026-11-27"}, "2026-12-02", "2026-11-01", nil, "2026-11-28", "2026-12-01", true},
		{"вчера отмечено", []string{"2026-12-01"}, "2026-12-02", "2026-11-01", nil, "2026-12-02", "2026-12-01", false},
		{"пуст только вчерашний день", []string{"2026-11-30"}, "2026-12-02", "2026-11-01", nil, "2026-12-01", "2026-12-01", false},
		{"ровно 2 дня", []string{"2026-11-29"}, "2026-12-02", "2026-11-01", nil, "2026-11-30", "2026-12-01", true},
		{"не раньше регистрации", nil, "2026-12-02", "2026-11-30", nil, "2026-11-30", "2026-12-01", true},
		{"зарегистрировался вчера", nil, "2026-12-02", "2026-12-01", nil, "2026-12-01", "2026-12-01", false},
		{"зарегистрировался сегодня", nil, "2026-12-02", "2026-12-02", nil, "2026-12-02", "2026-12-01", false},
		{"уже спрошенные дни не повторяются", nil, "2026-12-03", "2026-11-01", &asked, "2026-12-02", "2026-12-02", false},
		{"после спрошенных снова набралось 2 дня", nil, "2026-12-04", "2026-11-01", &asked, "2026-12-02", "2026-12-03", true},
		{"маркер старше окна не мешает", nil, "2026-12-10", "2026-11-01", &early, "2026-11-26", "2026-12-09", true},
		{"не дальше 14 дней", nil, "2026-12-31", "2026-01-01", nil, "2026-12-17", "2026-12-30", true},
		{"через границу года", []string{"2026-12-29"}, "2027-01-02", "2026-01-01", nil, "2026-12-30", "2027-01-01", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			known := map[Date]bool{}
			for _, k := range tt.known {
				known[date(k)] = true
			}

			from, to, ok := MissedRange(known, date(tt.today), date(tt.registered), tt.asked)
			if ok != tt.ok || !from.Equal(date(tt.from)) || !to.Equal(date(tt.to)) {
				t.Fatalf("got %s…%s ok=%v, want %s…%s ok=%v",
					from.Format("2006-01-02"), to.Format("2006-01-02"), ok, tt.from, tt.to, tt.ok)
			}
		})
	}
}

func TestDaysBetween(t *testing.T) {
	tests := []struct {
		from, to string
		want     int
	}{
		{"2026-11-28", "2026-12-01", 4},
		{"2026-12-01", "2026-12-01", 1},
		{"2026-12-02", "2026-12-01", 0},
		{"2026-03-28", "2026-03-30", 3}, // даты — полночь UTC, переход на летнее время не влияет
	}

	for _, tt := range tests {
		if got := DaysBetween(date(tt.from), date(tt.to)); got != tt.want {
			t.Errorf("%s…%s: got %d, want %d", tt.from, tt.to, got, tt.want)
		}
	}
}

func TestSleepBuckets(t *testing.T) {
	for _, b := range SleepBuckets {
		h, ok := b.Hours()
		if !ok || SleepBucketOf(h) != b {
			t.Errorf("%s: hours %v ok=%v → %s", b, h, ok, SleepBucketOf(h))
		}
	}

	if _, ok := SleepBucket("x").Hours(); ok {
		t.Error("unknown bucket accepted")
	}

	tests := []struct {
		hours float64
		want  SleepBucket
	}{
		{0, SleepShort}, {5.9, SleepShort}, {6, SleepNormal}, {8, SleepNormal}, {8.5, SleepLong}, {12, SleepLong},
	}

	for _, tt := range tests {
		if got := SleepBucketOf(tt.hours); got != tt.want {
			t.Errorf("%v: got %s, want %s", tt.hours, got, tt.want)
		}
	}
}
