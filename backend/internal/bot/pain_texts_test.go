package bot

import (
	"testing"
	"time"
)

func TestIsPainText(t *testing.T) {
	for s, want := range map[string]bool{
		"🤕 Болит": true, "Болит": true, "болит": true, " БОЛИТ! ": true,
		"не болит": false, "Болит голова": false, "": false, "/start": false,
	} {
		if got := isPainText(s); got != want {
			t.Errorf("isPainText(%q) = %v, want %v", s, got, want)
		}
	}
}

func TestPainData(t *testing.T) {
	started := time.Date(2026, 12, 4, 11, 20, 0, 0, time.UTC)
	data := painData(10, started)

	if len(data) > 64 {
		t.Fatalf("too long: %q", data)
	}

	n, got, ok := parsePain(data)
	if !ok || n != 10 || !got.Equal(started) {
		t.Fatalf("parse %q: %v %v %v", data, n, got, ok)
	}

	for _, bad := range []string{"pain:0:1764847200", "pain:11:1764847200", "pain:7", "pain:7:x", "pain:same", "pain:new:1764847200"} {
		if _, _, ok := parsePain(bad); ok {
			t.Errorf("%q must not parse", bad)
		}
	}
}

func TestPainTexts(t *testing.T) {
	at := time.Date(2026, 12, 4, 14, 20, 0, 0, time.UTC)

	tests := []struct{ got, want string }{
		{checkText(2 * time.Hour), "Прошло 2 часа. Как голова?"},
		{checkText(2*time.Hour + time.Minute), "Прошло 2 часа. Как голова?"},
		{checkText(4 * time.Hour), "Прошло 4 часа. Как голова?"},
		{checkText(5 * time.Hour), "Прошло 5 часов. Как голова?"},
		{checkText(50 * time.Minute), "Прошёл 1 час. Как голова?"},
		{checkText(21 * time.Hour), "Прошёл 21 час. Как голова?"},
		{checkinPainDay(at, 7), "За этот день уже записан приступ с 14:20, сила 7, поэтому день остаётся днём с болью. " +
			"Если запись ошибочная, её можно удалить в дневнике."},
	}

	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
}
