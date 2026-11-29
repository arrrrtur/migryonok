package reminders

import (
	"errors"
	"testing"
	"time"
)

func mustLoc(t *testing.T, name string) *time.Location {
	t.Helper()

	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("load %s: %v", name, err)
	}

	return loc
}

func utc(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}

	return t
}

func TestNextFireAt(t *testing.T) {
	tests := []struct {
		name  string
		tz    string
		local string
		mask  DaysMask
		after string
		want  string
	}{
		{
			name: "Москва 15:00 приходит в 12:00 UTC",
			tz:   "Europe/Moscow", local: "15:00", mask: EveryDay,
			after: "2026-11-29T08:00:00Z", want: "2026-11-29T12:00:00Z",
		},
		{
			name: "время сегодня уже прошло — завтра",
			tz:   "Europe/Moscow", local: "15:00", mask: EveryDay,
			after: "2026-11-29T12:00:00Z", want: "2026-11-30T12:00:00Z",
		},
		{
			name: "Берлин зимой UTC+1",
			tz:   "Europe/Berlin", local: "15:00", mask: EveryDay,
			after: "2026-01-15T00:00:00Z", want: "2026-01-15T14:00:00Z",
		},
		{
			name: "Берлин летом UTC+2",
			tz:   "Europe/Berlin", local: "15:00", mask: EveryDay,
			after: "2026-07-15T00:00:00Z", want: "2026-07-15T13:00:00Z",
		},
		{
			name: "весенний переход: 02:30 не существует, сдвиг на 03:30 CEST",
			tz:   "Europe/Berlin", local: "02:30", mask: EveryDay,
			after: "2026-03-28T23:00:00Z", want: "2026-03-29T01:30:00Z",
		},
		{
			name: "осенний переход: 02:30 дважды, берём первое",
			tz:   "Europe/Berlin", local: "02:30", mask: EveryDay,
			after: "2026-10-24T23:00:00Z", want: "2026-10-25T00:30:00Z",
		},
		{
			name: "Нью-Йорк после перехода на летнее время",
			tz:   "America/New_York", local: "09:00", mask: EveryDay,
			after: "2026-03-08T12:00:00Z", want: "2026-03-08T13:00:00Z",
		},
		{
			name: "только понедельник: из воскресенья в понедельник",
			tz:   "Europe/Moscow", local: "21:00", mask: 1, // бит 0 = пн
			after: "2026-11-29T10:00:00Z", want: "2026-11-30T18:00:00Z",
		},
		{
			name: "только воскресенье: из понедельника через неделю",
			tz:   "Europe/Moscow", local: "21:00", mask: 1 << 6,
			after: "2026-11-30T10:00:00Z", want: "2026-12-06T18:00:00Z",
		},
		{
			name: "Бишкек UTC+6: 15:00 приходит в 09:00 UTC",
			tz:   "Asia/Bishkek", local: "15:00", mask: EveryDay,
			after: "2026-11-29T05:00:00Z", want: "2026-11-29T09:00:00Z",
		},
		{
			name: "через полночь UTC назад: Москва 02:00 = 23:00 UTC предыдущего дня",
			tz:   "Europe/Moscow", local: "02:00", mask: EveryDay,
			after: "2026-11-29T10:00:00Z", want: "2026-11-29T23:00:00Z",
		},
		{
			name: "через полночь UTC вперёд: Лос-Анджелес 20:00 = 04:00 UTC следующего дня",
			tz:   "America/Los_Angeles", local: "20:00", mask: EveryDay,
			after: "2026-11-29T10:00:00Z", want: "2026-11-30T04:00:00Z",
		},
		{
			name: "только понедельник в Москве в 02:00: отправка в воскресенье по UTC",
			tz:   "Europe/Moscow", local: "02:00", mask: 1,
			after: "2026-11-25T00:00:00Z", want: "2026-11-29T23:00:00Z",
		},
		{
			name: "будни: из пятницы после времени — в понедельник",
			tz:   "Europe/Moscow", local: "09:00", mask: 0b0011111,
			after: "2026-11-27T07:00:00Z", want: "2026-11-30T06:00:00Z",
		},
		{
			name: "Берлин накануне перехода на летнее время, следующий день уже UTC+2",
			tz:   "Europe/Berlin", local: "15:00", mask: EveryDay,
			after: "2026-03-28T15:00:00Z", want: "2026-03-29T13:00:00Z",
		},
		{
			name: "Берлин накануне перехода на зимнее время, следующий день уже UTC+1",
			tz:   "Europe/Berlin", local: "15:00", mask: EveryDay,
			after: "2026-10-24T14:00:00Z", want: "2026-10-25T14:00:00Z",
		},
		{
			name: "полночь в зоне с отрицательным смещением",
			tz:   "America/Los_Angeles", local: "00:00", mask: EveryDay,
			after: "2026-11-29T07:59:00Z", want: "2026-11-29T08:00:00Z",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lt, err := ParseLocalTime(tt.local)
			if err != nil {
				t.Fatal(err)
			}

			got, err := NextFireAt(lt, mustLoc(t, tt.tz), tt.mask, utc(tt.after))
			if err != nil {
				t.Fatal(err)
			}

			if want := utc(tt.want); !got.Equal(want) {
				t.Fatalf("got %s, want %s", got.Format(time.RFC3339), want.Format(time.RFC3339))
			}

			if got.Location() != time.UTC {
				t.Fatalf("result must be in UTC, got %s", got.Location())
			}
		})
	}
}

func TestDaysMaskFromDB(t *testing.T) {
	tests := []struct {
		in      int16
		want    DaysMask
		wantErr bool
	}{
		{in: 0, want: 0},
		{in: 1, want: 1},
		{in: 127, want: EveryDay},
		{in: 128, wantErr: true},
		{in: -1, wantErr: true},
	}

	for _, tt := range tests {
		got, err := DaysMaskFromDB(tt.in)
		if tt.wantErr {
			if !errors.Is(err, ErrMaskOutOfRange) {
				t.Errorf("DaysMaskFromDB(%d): want ErrMaskOutOfRange, got %v", tt.in, err)
			}

			continue
		}

		if err != nil || got != tt.want {
			t.Errorf("DaysMaskFromDB(%d) = %d, %v; want %d", tt.in, got, err, tt.want)
		}
	}
}

func TestNextFireAtEmptyMask(t *testing.T) {
	_, err := NextFireAt(LocalTime{Hour: 9}, time.UTC, 0, time.Now())
	if !errors.Is(err, ErrEmptyMask) {
		t.Fatalf("got %v, want ErrEmptyMask", err)
	}
}

func TestShouldSend(t *testing.T) {
	fire := utc("2026-11-29T12:00:00Z")

	cases := map[string]struct {
		now  time.Time
		want bool
	}{
		"ещё рано":           {fire.Add(-time.Second), false},
		"вовремя":            {fire, true},
		"опоздали на час":    {fire.Add(time.Hour), true},
		"опоздали на 3 часа": {fire.Add(3 * time.Hour), false},
	}
	for name, c := range cases {
		if got := ShouldSend(fire, c.now); got != c.want {
			t.Errorf("%s: got %v, want %v", name, got, c.want)
		}
	}
}
