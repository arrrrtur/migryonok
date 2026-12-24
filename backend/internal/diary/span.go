package diary

import "time"

// Чипы длительности приступа. BucketOngoing — «Идёт сейчас».
const (
	BucketLt1h    = "lt1h"
	Bucket1to4h   = "1to4h"
	Bucket4to72h  = "4to72h"
	BucketAllDay  = "all_day"
	BucketOngoing = "ongoing"
)

// ActiveWindow — столько приступ считается идущим после последней отметки; потом его забыли закрыть.
const ActiveWindow = 72 * time.Hour

const day = 24 * time.Hour

// End — конец приступа. At = nil и Unknown = false — приступ идёт; Unknown — точный конец
// неизвестен, и выдумывать длительность нельзя.
type End struct {
	At      *time.Time
	Unknown bool
}

// Ongoing — приступ идёт.
func (e End) Ongoing() bool { return e.At == nil && !e.Unknown }

// EndFor — конец приступа по чипу длительности, когда время конца не указано: короткие чипы дают
// верхнюю границу, «Весь день» — полночь после дня начала, оба не позже now. «4–72 ч» слишком
// широк: конец неизвестен. «Идёт сейчас» и пустой чип — приступ идёт.
func EndFor(bucket *string, started, now time.Time, loc *time.Location) End {
	if bucket == nil {
		return End{}
	}

	var at time.Time

	switch *bucket {
	case BucketLt1h:
		at = started.Add(time.Hour)
	case Bucket1to4h:
		at = started.Add(4 * time.Hour)
	case BucketAllDay:
		y, m, d := started.In(loc).Date()
		at = time.Date(y, m, d+1, 0, 0, 0, 0, loc).UTC()
	case Bucket4to72h:
		return End{Unknown: true}
	default:
		return End{}
	}

	if at.After(now) {
		at = now
	}

	if at.Before(started) {
		at = started
	}

	return End{At: &at}
}

// BucketFor — чип по настоящей длительности. «Весь день» выбирает сам пользователь: chosen
// сохраняется, пока приступ не длиннее суток.
func BucketFor(started, ended time.Time, chosen *string) string {
	d := ended.Sub(started)

	switch {
	case chosen != nil && *chosen == BucketAllDay && d <= day:
		return BucketAllDay
	case d <= time.Hour:
		return BucketLt1h
	case d <= 4*time.Hour:
		return Bucket1to4h
	default:
		return Bucket4to72h
	}
}

// LastDate — последняя локальная дата боли; nil, пока приступ идёт. Конец ровно в полночь
// относится к предыдущему дню. Для неизвестного конца это день начала: дни приёмов лекарств
// добавляет запрос RefreshUnknownSpan.
func LastDate(started time.Time, e End, loc *time.Location) *Date {
	if e.Ongoing() {
		return nil
	}

	last := LocalDate(started, loc)

	if !e.Unknown {
		if d := LocalDate(e.At.Add(-time.Nanosecond), loc); d.After(last) {
			last = d
		}
	}

	return &last
}

// SpanDays — дни приступа от first до last, но не позже today: у идущего приступа last — предел
// в 72 часа. День начала входит всегда.
func SpanDays(first, last, today Date) []Date {
	if last.After(today) {
		last = today
	}

	out := []Date{first}
	for d := first.AddDate(0, 0, 1); !d.After(last); d = d.AddDate(0, 0, 1) {
		out = append(out, d)
	}

	return out
}
