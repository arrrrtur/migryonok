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

func TestPainMedData(t *testing.T) {
	a, m, ok := parsePainMed(painMedData(42, 0))
	if !ok || a != 42 || m != 0 {
		t.Fatalf("parse: %v %v %v", a, m, ok)
	}

	for _, bad := range []string{"pmed:42", "pmed:0:1", "pmed:x:1", "pmed:1:-1"} {
		if _, _, ok := parsePainMed(bad); ok {
			t.Errorf("%q must not parse", bad)
		}
	}
}

func TestCheckData(t *testing.T) {
	answer, id, ok := parseCheck(checkData(checkStill, 7))
	if !ok || answer != checkStill || id != 7 {
		t.Fatalf("parse: %v %v %v", answer, id, ok)
	}

	for _, bad := range []string{"achk:maybe:7", "achk:end:0", "achk:end"} {
		if _, _, ok := parseCheck(bad); ok {
			t.Errorf("%q must not parse", bad)
		}
	}
}

func TestPainTexts(t *testing.T) {
	at := time.Date(2026, 12, 4, 14, 20, 0, 0, time.UTC)

	tests := []struct{ got, want string }{
		{painRecorded(at, 7), "Записал приступ с 14:20, сила 7. Приняли что-нибудь?"},
		{painSummary(at, 7, "Суматриптан"), "Записал приступ с 14:20, сила 7. Лекарство: суматриптан."},
		{painSummary(at, 3, ""), "Записал приступ с 14:20, сила 3. Без лекарства."},
		{painMedReply("Суматриптан", at.Add(time.Minute)), "Отметил: суматриптан в 14:21. Отдыхайте. Через 2 часа спрошу, прошло ли."},
		{painMedReply("", at), "Хорошо. Отдыхайте. Через 2 часа спрошу, прошло ли."},
		{painOngoing(at, 7), "Приступ с 14:20 (сила 7) ещё идёт. Это он же или новый?"},
		{checkText(2 * time.Hour), "Прошло 2 часа. Как голова?"},
		{checkText(2*time.Hour + time.Minute), "Прошло 2 часа. Как голова?"},
		{checkText(4 * time.Hour), "Прошло 4 часа. Как голова?"},
		{checkText(5 * time.Hour), "Прошло 5 часов. Как голова?"},
		{checkText(50 * time.Minute), "Прошёл 1 час. Как голова?"},
		{checkText(21 * time.Hour), "Прошёл 21 час. Как голова?"},
		{checkEndReply(at.Add(2*time.Hour+time.Minute), 2*time.Hour+time.Minute), "Ура! Отметил конец приступа в 16:21, он длился 2 ч."},
		{checkEndReply(at, 2*time.Hour+14*time.Minute), "Ура! Отметил конец приступа в 14:20, он длился 2 ч 15 мин."},
		{checkEndReply(at, 2*time.Hour), "Ура! Отметил конец приступа в 14:20, он длился 2 ч."},
		{checkEndReply(at, 40*time.Minute), "Ура! Отметил конец приступа в 14:20, он длился 40 мин."},
		{checkinPainDay(at, 7), "За этот день уже записан приступ с 14:20, сила 7, поэтому день остаётся днём с болью. " +
			"Если запись ошибочная, её можно удалить в дневнике."},
	}

	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
}
