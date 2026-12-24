package bot

import (
	"testing"
	"time"
)

func TestCheckinData(t *testing.T) {
	day := time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
	data := checkinData(answerMild, day)

	if data != "checkin:mild:2026-11-29" || len(data) > 64 {
		t.Fatalf("data %q", data)
	}

	answer, got, ok := parseCheckin(data)
	if !ok || answer != answerMild || !got.Equal(day) {
		t.Fatalf("parse: %v %v %v", answer, got, ok)
	}

	for _, bad := range []string{"checkin:mild", "checkin:maybe:2026-11-29", "checkin:none:29.11"} {
		if _, _, ok := parseCheckin(bad); ok {
			t.Errorf("%q must not parse", bad)
		}
	}
}

func TestParseIDData(t *testing.T) {
	id, v, ok := parseIDData("relief:42:partial", reliefPrefix)
	if !ok || id != 42 || v != "partial" {
		t.Fatalf("relief: %d %q %v", id, v, ok)
	}

	if _, _, ok := parseIDData("relief:x:full", reliefPrefix); ok {
		t.Fatal("bad id must fail")
	}
}

func TestTexts(t *testing.T) {
	at := time.Date(2026, 11, 27, 16, 30, 0, 0, time.UTC)
	if got := followupText("Суматриптан", "50 мг", at); got != "Вы приняли суматриптан 50 мг в 16:30. Помогло?" {
		t.Errorf("followup: %q", got)
	}

	avg := 5.5
	if got := weeklyText(2, &avg, 1); got != "Итоги недели: дней с болью — 2, средняя сила — 5,5, дней с таблетками — 1." {
		t.Errorf("weekly: %q", got)
	}

	for n, want := range map[int]string{1: "день", 2: "дня", 5: "дней", 11: "дней", 21: "день", 23: "дня"} {
		if got := daysWord(n); got != want {
			t.Errorf("daysWord(%d) = %q, want %q", n, got, want)
		}
	}

	if got := checkinFreeReply(3); got != "Записал день без боли. Серия: 3 дня 🌿" {
		t.Errorf("checkin: %q", got)
	}

	day := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	if got := dayQuestion(day, day.AddDate(0, 0, 1)); got != "Как голова была 28 ноября?" {
		t.Errorf("day question: %q", got)
	}
}

func TestDoseTexts(t *testing.T) {
	d := func(s string) time.Time {
		v, _ := time.Parse(time.DateOnly, s)
		return v
	}
	last := d("2026-12-01")

	tests := []struct{ got, want string }{
		{doseEveText("эренумаб 140 мг", &last, d("2026-12-28")), "Завтра укол: эренумаб 140 мг. Прошло 27 дней с прошлого, 1 декабря."},
		{doseEveText("эренумаб 140 мг", &last, d("2026-12-02")), "Завтра укол: эренумаб 140 мг. Прошёл 1 день с прошлого, 1 декабря."},
		{doseEveText("эренумаб 140 мг", &last, d("2026-12-23")), "Завтра укол: эренумаб 140 мг. Прошло 22 дня с прошлого, 1 декабря."},
		{doseEveText("ботокс", nil, d("2026-12-28")), "Завтра укол: ботокс."},
		{doseDayText("эренумаб 140 мг"), "Сегодня день укола: эренумаб 140 мг."},
		{doseTakenReply(d("2026-12-29"), d("2026-12-29"), d("2027-01-26")), "Записал. Следующий укол — 26 января."},
		{doseTakenReply(d("2026-12-27"), d("2026-12-29"), d("2027-01-24")), "Записал укол 27 декабря. Следующий — 24 января."},
		{medTitle("Эренумаб", "140 мг"), "эренумаб 140 мг"},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
}

func TestDoseDay(t *testing.T) {
	today, _ := time.Parse(time.DateOnly, "2026-12-29")

	tests := []struct {
		action  string
		day     string
		taken   bool
		wantErr bool
	}{
		{"done", "2026-12-29", true, false},
		{"tomorrow", "2026-12-29", false, false},
		{"on:2026-12-27", "2026-12-27", true, false},
		{"on:2026-11-28", "2026-11-28", true, false},
		{"on:2026-11-27", "", false, true}, // старше 31 дня
		{"on:2026-12-30", "", false, true}, // в будущем
		{"on:вчера", "", false, true},
		{"later", "", false, true},
	}
	for _, tt := range tests {
		day, taken, err := doseDay(tt.action, today)
		if (err != nil) != tt.wantErr {
			t.Errorf("%s: err = %v", tt.action, err)
			continue
		}

		if !tt.wantErr && (day.Format(time.DateOnly) != tt.day || taken != tt.taken) {
			t.Errorf("%s: got %s %v, want %s %v", tt.action, day.Format(time.DateOnly), taken, tt.day, tt.taken)
		}
	}
}

func TestVisitPrepText(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Moscow")
	got := visitPrepText(time.Date(2026, 12, 15, 11, 0, 0, 0, loc))

	want := "Через 3 дня приём у врача: 15 декабря, 11:00. Соберите отчёт и пройдите MIDAS, если давно не проходили."
	if got != want {
		t.Fatalf("got %q", got)
	}
}
