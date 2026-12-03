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

	if got := checkinReply(answerNone, 3); got != "Отлично! Серия без боли: 3 дня 🌿" {
		t.Errorf("checkin: %q", got)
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
