package reminders

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

func day(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}

	return t
}

func TestNextDoseFireAt(t *testing.T) {
	tests := []struct {
		name     string
		tz       string
		local    string
		due      string
		interval int
		after    string
		want     string
	}{
		{
			name: "накануне: Москва 10:00 → 07:00 UTC",
			tz:   "Europe/Moscow", local: "10:00", due: "2026-12-29", interval: 28,
			after: "2026-12-27T12:00:00Z", want: "2026-12-28T07:00:00Z",
		},
		{
			name: "после напоминания накануне — в день приёма",
			tz:   "Europe/Moscow", local: "10:00", due: "2026-12-29", interval: 28,
			after: "2026-12-28T07:00:00Z", want: "2026-12-29T07:00:00Z",
		},
		{
			name: "приём не отмечен — следующий цикл, накануне 26 января",
			tz:   "Europe/Moscow", local: "10:00", due: "2026-12-29", interval: 28,
			after: "2026-12-29T07:00:00Z", want: "2027-01-25T07:00:00Z",
		},
		{
			name: "после долгого простоя — ближайший будущий цикл",
			tz:   "Europe/Moscow", local: "10:00", due: "2026-01-01", interval: 28,
			after: "2026-12-01T00:00:00Z", want: "2026-12-02T07:00:00Z", // 1 января + 12·28 = 3 декабря
		},
		{
			name: "Берлин через переход на летнее время: 09:00 CEST = 07:00 UTC",
			tz:   "Europe/Berlin", local: "09:00", due: "2027-04-01", interval: 84,
			after: "2027-02-10T00:00:00Z", want: "2027-03-31T07:00:00Z",
		},
		{
			name: "Берлин зимой: 09:00 CET = 08:00 UTC",
			tz:   "Europe/Berlin", local: "09:00", due: "2027-01-20", interval: 84,
			after: "2027-01-10T00:00:00Z", want: "2027-01-19T08:00:00Z",
		},
		{
			name: "накануне — день весеннего перехода, 02:30 не существует → 03:30 CEST",
			tz:   "Europe/Berlin", local: "02:30", due: "2027-03-29", interval: 30,
			after: "2027-03-27T00:00:00Z", want: "2027-03-28T01:30:00Z",
		},
		{
			name: "Бишкек: отправка в UTC приходится на предыдущий день",
			tz:   "Asia/Bishkek", local: "03:00", due: "2026-12-29", interval: 90,
			after: "2026-12-20T00:00:00Z", want: "2026-12-27T21:00:00Z",
		},
		{
			name: "интервал 2 дня: накануне следующего совпадает с днём после",
			tz:   "UTC", local: "09:00", due: "2026-12-10", interval: 2,
			after: "2026-12-10T09:00:00Z", want: "2026-12-11T09:00:00Z",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lt, err := ParseLocalTime(tt.local)
			if err != nil {
				t.Fatal(err)
			}

			got, err := NextDoseFireAt(lt, mustLoc(t, tt.tz), day(tt.due), tt.interval, utc(tt.after))
			if err != nil {
				t.Fatal(err)
			}

			if want := utc(tt.want); !got.Equal(want) {
				t.Errorf("got %s, want %s", got.Format(time.RFC3339), want.Format(time.RFC3339))
			}
		})
	}
}

func TestNextDoseFireAtBadInterval(t *testing.T) {
	for _, n := range []int{0, 1, 367} {
		_, err := NextDoseFireAt(LocalTime{Hour: 9}, time.UTC, day("2026-12-29"), n, utc("2026-12-01T00:00:00Z"))
		if !errors.Is(err, ErrInterval) {
			t.Errorf("interval %d: err = %v", n, err)
		}
	}
}

func TestDoseDay(t *testing.T) {
	tests := []struct {
		name     string
		fire     string
		tz       string
		due      string
		interval int
		wantDay  string
		wantEve  bool
	}{
		{"накануне", "2026-12-28T07:00:00Z", "Europe/Moscow", "2026-12-29", 28, "2026-12-29", true},
		{"в день", "2026-12-29T07:00:00Z", "Europe/Moscow", "2026-12-29", 28, "2026-12-29", false},
		{"следующий цикл накануне", "2027-01-25T07:00:00Z", "Europe/Moscow", "2026-12-29", 28, "2027-01-26", true},
		{"следующий цикл в день", "2027-01-26T07:00:00Z", "Europe/Moscow", "2026-12-29", 28, "2027-01-26", false},
		{"локальная дата, а не UTC", "2026-12-27T21:00:00Z", "Asia/Bishkek", "2026-12-29", 90, "2026-12-29", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, eve := DoseDay(utc(tt.fire), mustLoc(t, tt.tz), day(tt.due), tt.interval)
			if !got.Equal(day(tt.wantDay)) || eve != tt.wantEve {
				t.Errorf("got %s eve=%v, want %s eve=%v", got.Format(time.DateOnly), eve, tt.wantDay, tt.wantEve)
			}
		})
	}
}

func TestNextFor(t *testing.T) {
	n, due := int16(28), day("2026-12-29")
	pgTime := ToPgTime(LocalTime{Hour: 10})
	after := utc("2026-12-27T12:00:00Z")

	daily := db.Reminder{Tz: "Europe/Moscow", LocalTime: pgTime, DaysMask: int16(EveryDay)}
	if got, err := NextFor(daily, after); err != nil || !got.Equal(utc("2026-12-28T07:00:00Z")) {
		t.Errorf("daily: %s %v", got, err)
	}

	dose := daily
	dose.IntervalDays, dose.DueOn = &n, &due

	if got, err := NextFor(dose, utc("2026-12-28T08:00:00Z")); err != nil || !got.Equal(utc("2026-12-29T07:00:00Z")) {
		t.Errorf("dose: %s %v", got, err)
	}

	dose.DueOn = nil
	if _, err := NextFor(dose, after); err == nil {
		t.Error("interval without due date must fail")
	}

	if _, err := NextFor(db.Reminder{Tz: "UTC", LocalTime: pgtype.Time{}}, after); err == nil {
		t.Error("null local_time must fail")
	}
}
