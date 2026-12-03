package reminders

import (
	"errors"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// Режим «раз в N дней» (уколы профилактики): напоминание накануне и в день приёма.
//
// Источник правды — local_time + tz + interval_days + due_on (локальная дата ближайшего
// приёма). Даты здесь — полночь UTC, как pgx отдаёт тип date.

// Границы интервала: при N = 1 это ежедневный режим по маске.
const (
	MinIntervalDays = 2
	MaxIntervalDays = 366
)

// ErrInterval — интервал вне MinIntervalDays…MaxIntervalDays.
var ErrInterval = errors.New("reminders: interval out of range")

// DueAfter — дата следующего приёма через interval дней после приёма day.
func DueAfter(day time.Time, interval int) time.Time { return day.AddDate(0, 0, interval) }

// NextDoseFireAt возвращает ближайший момент (в UTC) строго после after, когда в зоне loc
// наступает lt накануне или в день приёма. Если оба момента цикла due прошли, а приём не
// отмечен, расписание продолжается циклами due + k·interval.
func NextDoseFireAt(lt LocalTime, loc *time.Location, due time.Time, interval int, after time.Time) (time.Time, error) {
	if loc == nil {
		return time.Time{}, errors.New("reminders: nil location")
	}

	if interval < MinIntervalDays || interval > MaxIntervalDays {
		return time.Time{}, ErrInterval
	}

	// Пропускаем целые прошедшие циклы, чтобы не перебирать годы после долгого простоя.
	y, m, d := after.In(loc).Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)

	k := 0
	if passed := daysBetween(due, today); passed > interval {
		k = passed/interval - 1
	}

	for ; ; k++ {
		day := due.AddDate(0, 0, k*interval)
		for _, fire := range []time.Time{day.AddDate(0, 0, -1), day} {
			t := resolveWallClock(fire.Year(), fire.Month(), fire.Day(), lt, loc)
			if t.After(after) {
				return t.UTC(), nil
			}
		}
	}
}

// DoseDay по моменту отправки определяет дату приёма этого цикла и то, пришло ли
// напоминание накануне (eve) или в сам день.
func DoseDay(fireAt time.Time, loc *time.Location, due time.Time, interval int) (day time.Time, eve bool) {
	y, m, d := fireAt.In(loc).Date()
	local := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)

	if interval > 0 && mod(daysBetween(due, local), interval) == 0 {
		return local, false
	}

	return local.AddDate(0, 0, 1), true
}

// NextFor считает next_fire_at напоминания по его режиму: «раз в N дней» или по маске дней.
// Единая точка расчёта для воркера, смены таймзоны и сохранения напоминания.
func NextFor(r db.Reminder, after time.Time) (time.Time, error) {
	loc, err := time.LoadLocation(r.Tz)
	if err != nil {
		return time.Time{}, err
	}

	lt, err := FromPgTime(r.LocalTime)
	if err != nil {
		return time.Time{}, err
	}

	if r.IntervalDays != nil {
		if r.DueOn == nil {
			return time.Time{}, errors.New("reminders: interval without due date")
		}

		return NextDoseFireAt(lt, loc, *r.DueOn, int(*r.IntervalDays), after)
	}

	mask, err := DaysMaskFromDB(r.DaysMask)
	if err != nil {
		return time.Time{}, err
	}

	return NextFireAt(lt, loc, mask, after)
}

// daysBetween — число календарных дней от a до b (даты — полночь UTC).
func daysBetween(a, b time.Time) int { return int(b.Sub(a).Hours() / 24) }

func mod(a, n int) int { return ((a % n) + n) % n }
