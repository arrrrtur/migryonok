package bot

import (
	"testing"
	"time"
)

func day(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}

	return d
}

func TestMissedData(t *testing.T) {
	from, to := day("2026-11-28"), day("2026-12-01")

	for _, a := range []string{missedNone, missedPain, missedUnknown} {
		data := missedData(a, from, to)
		if len(data) > 64 {
			t.Fatalf("%q longer than 64 bytes", data)
		}

		answer, f, tt, ok := parseMissed(data)
		if !ok || answer != a || !f.Equal(from) || !tt.Equal(to) {
			t.Fatalf("parse %q: %v %v %v %v", data, answer, f, tt, ok)
		}
	}

	for _, bad := range []string{
		"missed:none:2026-11-28", "missed:maybe:2026-11-28:2026-12-01",
		"missed:none:2026-12-01:2026-11-28", "missed:none:28.11:01.12",
	} {
		if _, _, _, ok := parseMissed(bad); ok {
			t.Errorf("%q must not parse", bad)
		}
	}
}

func TestMissedTexts(t *testing.T) {
	tests := []struct{ got, want string }{
		{missedText(day("2026-11-28"), day("2026-12-01")),
			"Кажется, мы не виделись 4 дня: 28 ноября – 1 декабря. Голова в эти дни болела?"},
		{missedText(day("2026-12-25"), day("2027-01-05")),
			"Кажется, мы не виделись 12 дней: 25 декабря – 5 января. Голова в эти дни болела?"},
		{missedButton(missedNone, 4), "Все 4 дня без боли"},
		{missedButton(missedNone, 5), "Все 5 дней без боли"},
		{missedButton(missedNone, 2), "Оба дня без боли"},
		{missedButton(missedPain, 4), "Болела, отмечу в календаре"},
		{missedButton(missedUnknown, 4), "Не помню"},
		{missedReply(missedNone, 4), "Записал 4 спокойных дня. А как сегодня?"},
		{missedReply(missedNone, 11), "Записал 11 спокойных дней. А как сегодня?"},
		{missedReply(missedNone, 21), "Записал 21 спокойный день. А как сегодня?"},
		{missedReply(missedUnknown, 4), "Ничего страшного, оставлю эти дни без отметок. А как сегодня?"},
	}

	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
}

func TestFactorData(t *testing.T) {
	d := day("2026-12-02")

	tests := []struct {
		kind, value string
		ok          bool
	}{
		{factorSleep, "lt6", true}, {factorSleep, "6to8", true}, {factorSleep, "gt8", true},
		{factorStress, "low", true}, {factorStress, "mid", true}, {factorStress, "high", true},
		{factorSleep, "low", false}, {factorStress, "lt6", false}, {"mood", "low", false},
	}

	for _, tt := range tests {
		data := factorData(tt.kind, tt.value, d)
		if len(data) > 64 {
			t.Fatalf("%q longer than 64 bytes", data)
		}

		kind, value, got, ok := parseFactor(data)
		if ok != tt.ok || ok && (kind != tt.kind || value != tt.value || !got.Equal(d)) {
			t.Errorf("%q: %q %q %v ok=%v", data, kind, value, got, ok)
		}
	}

	for _, bad := range []string{factorOffData, "factor:sleep:lt6", "factor:sleep:lt6:2.12.2026"} {
		if _, _, _, ok := parseFactor(bad); ok {
			t.Errorf("%q must not parse", bad)
		}
	}
}
