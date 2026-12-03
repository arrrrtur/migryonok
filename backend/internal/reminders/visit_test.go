package reminders

import (
	"testing"
	"time"
)

func TestVisitPrepAt(t *testing.T) {
	tests := []struct {
		name       string
		tz         string
		visitLocal string // время приёма «на часах» в tz
		now        string // UTC
		want       string // UTC, пусто — напоминание не нужно
	}{
		{"Москва", "Europe/Moscow", "2026-12-15 11:00", "2026-12-03T18:00:00Z", "2026-12-12T08:00:00Z"},
		{"Бишкек", "Asia/Bishkek", "2026-12-15 09:30", "2026-12-03T18:00:00Z", "2026-12-12T03:30:00Z"},
		// Приём после перехода на летнее время, напоминание — до него.
		{"Берлин через весенний переход", "Europe/Berlin", "2027-03-30 09:00", "2027-03-01T00:00:00Z", "2027-03-27T08:00:00Z"},
		// Напоминание в день перехода, 02:30 не существует — сдвиг вперёд на час.
		{"Берлин, несуществующее время", "Europe/Berlin", "2027-03-31 02:30", "2027-03-01T00:00:00Z", "2027-03-28T01:30:00Z"},
		{"Через месяц через границу года", "Europe/Moscow", "2027-01-02 10:00", "2026-12-03T18:00:00Z", "2026-12-30T07:00:00Z"},
		{"Через 2 дня — не нужно", "Europe/Moscow", "2026-12-05 11:00", "2026-12-03T18:00:00Z", ""},
		{"Ровно сейчас — не нужно", "Europe/Moscow", "2026-12-15 11:00", "2026-12-12T08:00:00Z", ""},
	}
	for _, tt := range tests {
		loc, err := time.LoadLocation(tt.tz)
		if err != nil {
			t.Fatal(err)
		}

		visit, err := time.ParseInLocation("2006-01-02 15:04", tt.visitLocal, loc)
		if err != nil {
			t.Fatal(err)
		}

		now, _ := time.Parse(time.RFC3339, tt.now)

		got, ok, err := VisitPrepAt(visit, loc, now)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}

		if tt.want == "" {
			if ok {
				t.Errorf("%s: want no reminder, got %s", tt.name, got)
			}

			continue
		}

		want, _ := time.Parse(time.RFC3339, tt.want)
		if !ok || !got.Equal(want) {
			t.Errorf("%s: got %s ok=%v, want %s", tt.name, got, ok, want)
		}
	}

	if _, _, err := VisitPrepAt(time.Now(), nil, time.Now()); err == nil {
		t.Error("nil location must fail")
	}
}
