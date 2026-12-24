package diary

import (
	"testing"
	"time"
)

func TestEndFor(t *testing.T) {
	msk, _ := time.LoadLocation("Europe/Moscow")
	start := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC) // 12:00 по Москве
	later := start.Add(30 * 24 * time.Hour)

	tests := []struct {
		name    string
		bucket  *string
		now     time.Time
		end     *time.Time
		unknown bool
	}{
		{"без чипа — идёт", nil, later, nil, false},
		{"идёт сейчас", new(BucketOngoing), later, nil, false},
		{"меньше часа", new(BucketLt1h), later, new(start.Add(time.Hour)), false},
		{"1–4 часа", new(Bucket1to4h), later, new(start.Add(4 * time.Hour)), false},
		{"конец не позже сейчас", new(Bucket1to4h), start.Add(time.Hour), new(start.Add(time.Hour)), false},
		{"весь день — до полуночи", new(BucketAllDay), later, new(time.Date(2026, 11, 28, 21, 0, 0, 0, time.UTC)), false},
		{"4–72 часа — неизвестно", new(Bucket4to72h), later, nil, true},
		{"часы телефона спешат", new(BucketLt1h), start.Add(-time.Minute), new(start), false},
	}
	for _, tt := range tests {
		got := EndFor(tt.bucket, start, tt.now, msk)
		if got.Unknown != tt.unknown || (got.At == nil) != (tt.end == nil) || got.At != nil && !got.At.Equal(*tt.end) {
			t.Errorf("%s: got %v unknown=%v, want %v unknown=%v", tt.name, got.At, got.Unknown, tt.end, tt.unknown)
		}
	}
}

func TestBucketFor(t *testing.T) {
	start := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)

	tests := []struct {
		length time.Duration
		chosen *string
		want   string
	}{
		{0, nil, BucketLt1h},
		{time.Hour, nil, BucketLt1h},
		{3 * time.Hour, new(BucketOngoing), Bucket1to4h},
		{4 * time.Hour, new(BucketLt1h), Bucket1to4h},
		{5 * time.Hour, nil, Bucket4to72h},
		{15 * time.Hour, new(BucketAllDay), BucketAllDay},
		{30 * time.Hour, new(BucketAllDay), Bucket4to72h},
	}
	for _, tt := range tests {
		if got := BucketFor(start, start.Add(tt.length), tt.chosen); got != tt.want {
			t.Errorf("%v: got %s, want %s", tt.length, got, tt.want)
		}
	}
}

func TestLastDate(t *testing.T) {
	msk, _ := time.LoadLocation("Europe/Moscow")
	ny, _ := time.LoadLocation("America/New_York")
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}

		return v
	}

	tests := []struct {
		name    string
		loc     *time.Location
		start   string
		end     string
		unknown bool
		want    string
	}{
		{"идёт", msk, "2026-11-10T09:00:00+03:00", "", false, ""},
		{"неизвестен", msk, "2026-11-10T09:00:00+03:00", "", true, "2026-11-10"},
		{"трое суток", msk, "2026-11-10T09:00:00+03:00", "2026-11-12T20:00:00+03:00", false, "2026-11-12"},
		{"после полуночи", msk, "2026-11-10T23:00:00+03:00", "2026-11-11T01:00:00+03:00", false, "2026-11-11"},
		{"ровно в полночь", msk, "2026-11-10T23:00:00+03:00", "2026-11-11T00:00:00+03:00", false, "2026-11-10"},
		{"нулевая длина в полночь", msk, "2026-11-10T00:00:00+03:00", "2026-11-10T00:00:00+03:00", false, "2026-11-10"},
		{"день перевода часов", ny, "2026-11-01T00:30:00-04:00", "2026-11-02T00:00:00-05:00", false, "2026-11-01"},
	}
	for _, tt := range tests {
		e := End{Unknown: tt.unknown}
		if tt.end != "" {
			e.At = new(at(tt.end))
		}

		got := ""
		if d := LastDate(at(tt.start), e, tt.loc); d != nil {
			got = d.Format(time.DateOnly)
		}

		if got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestSpanDays(t *testing.T) {
	tests := []struct {
		first, last, today string
		want               int
	}{
		{"2026-11-10", "2026-11-12", "2026-11-30", 3},
		{"2026-11-10", "2026-11-13", "2026-11-11", 2},
		{"2026-11-10", "2026-11-10", "2026-11-10", 1},
		{"2026-11-10", "2026-11-12", "2026-11-09", 1}, // часовой пояс сменился: день начала остаётся
	}
	for _, tt := range tests {
		if got := SpanDays(date(tt.first), date(tt.last), date(tt.today)); len(got) != tt.want || !got[0].Equal(date(tt.first)) {
			t.Errorf("%s..%s: %v", tt.first, tt.last, got)
		}
	}
}
