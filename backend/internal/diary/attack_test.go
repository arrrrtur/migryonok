package diary

import (
	"errors"
	"testing"
	"time"
)

func TestValidateZones(t *testing.T) {
	tests := []struct {
		name  string
		zones []Zone
		ok    bool
	}{
		{"пусто", nil, true},
		{"висок и эпицентр в глазу", []Zone{{"temple_l", 1}, {"eye_l", 2}}, true},
		{"все зоны", allZones(), true},
		{"за ухом, челюсть и шея", []Zone{{"behind_ear_l", 2}, {"jaw_r", 1}, {"nape_l", 1}}, true},
		{"неизвестная зона", []Zone{{"nose", 1}}, false},
		{"повтор", []Zone{{"crown", 1}, {"crown", 2}}, false},
		{"два эпицентра", []Zone{{"fore_c", 2}, {"occ_l", 2}}, false},
		{"уровень 3", []Zone{{"fore_c", 3}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateZones(tt.zones)
			if (err == nil) != tt.ok {
				t.Fatalf("err = %v, want ok=%v", err, tt.ok)
			}

			if err != nil && !errors.Is(err, ErrInvalid) {
				t.Fatalf("want ErrInvalid, got %v", err)
			}
		})
	}
}

func allZones() []Zone {
	z := make([]Zone, 0, len(ZoneIDs))
	for _, id := range ZoneIDs {
		z = append(z, Zone{ID: id, Level: 1})
	}

	return z
}

func TestEndFor(t *testing.T) {
	start := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	str := func(s string) *string { return &s }

	tests := []struct {
		bucket *string
		want   *time.Duration
	}{
		{nil, nil},
		{str("ongoing"), nil},
		{str("lt1h"), new(time.Hour)},
		{str("1to4h"), new(4 * time.Hour)},
		{str("4to72h"), new(72 * time.Hour)},
		{str("all_day"), new(24 * time.Hour)},
	}
	for _, tt := range tests {
		got := EndFor(tt.bucket, start)
		switch {
		case tt.want == nil && got != nil:
			t.Errorf("%v: got %v, want nil", tt.bucket, got)
		case tt.want != nil && (got == nil || !got.Equal(start.Add(*tt.want))):
			t.Errorf("%v: got %v, want +%v", *tt.bucket, got, *tt.want)
		}
	}
}

func TestLocalDate(t *testing.T) {
	msk, _ := time.LoadLocation("Europe/Moscow")

	tests := []struct {
		at   string
		want string
	}{
		{"2026-11-29T20:30:00Z", "2026-11-29"}, // 23:30 по Москве
		{"2026-11-29T21:30:00Z", "2026-11-30"}, // 00:30 по Москве
	}
	for _, tt := range tests {
		at, _ := time.Parse(time.RFC3339, tt.at)
		if got := LocalDate(at, msk).Format("2006-01-02"); got != tt.want {
			t.Errorf("%s: got %s, want %s", tt.at, got, tt.want)
		}
	}
}

func TestValidateSet(t *testing.T) {
	if err := ValidateSet("character", []string{"pulsating", "dull"}, Characters); err != nil {
		t.Fatal(err)
	}

	if err := ValidateSet("character", []string{"pulsating", "pulsating"}, Characters); err == nil {
		t.Fatal("duplicate must fail")
	}

	if err := ValidateSet("radiates", []string{"ear"}, Radiates); err == nil {
		t.Fatal("unknown must fail")
	}
}

func TestNewAttackValues(t *testing.T) {
	cases := []struct {
		field   string
		vs      []string
		allowed []string
		ok      bool
	}{
		{"symptoms", []string{"nausea", "vomiting", "worse_on_activity"}, Symptoms, true},
		{"symptoms", []string{"dizziness"}, Symptoms, false},
		{"aura_types", []string{"visual", "sensory", "speech"}, AuraTypes, true},
		{"aura_types", []string{"smell"}, AuraTypes, false},
	}
	for _, c := range cases {
		if err := ValidateSet(c.field, c.vs, c.allowed); (err == nil) != c.ok {
			t.Errorf("%s %v: err %v, want ok=%v", c.field, c.vs, err, c.ok)
		}
	}

	enums := []struct {
		field   string
		v       string
		allowed []string
		ok      bool
	}{
		{"impact", "bedridden", Impacts, true},
		{"impact", "sick_leave", Impacts, false},
		{"aura_duration", "gt60m", AuraDurations, true},
		{"aura_duration", "1h", AuraDurations, false},
		{"aura_timing", "without", AuraTimings, true},
		{"aura_timing", "after", AuraTimings, false},
	}
	for _, c := range enums {
		if err := ValidateEnum(c.field, &c.v, c.allowed); (err == nil) != c.ok {
			t.Errorf("%s %q: err %v, want ok=%v", c.field, c.v, err, c.ok)
		}
	}
}

func TestHasAura(t *testing.T) {
	cases := []struct {
		symptoms []string
		want     bool
	}{
		{nil, false},
		{[]string{"nausea"}, false},
		{[]string{"nausea", "aura"}, true},
	}
	for _, c := range cases {
		if got := HasAura(c.symptoms); got != c.want {
			t.Errorf("HasAura(%v) = %v, want %v", c.symptoms, got, c.want)
		}
	}
}
