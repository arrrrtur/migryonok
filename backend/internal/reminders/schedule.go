// Package reminders считает моменты отправки напоминаний.
//
// Источник правды: локальное время «на часах» (LocalTime) + IANA-таймзона
// пользователя. В БД дополнительно хранится next_fire_at в UTC — это кэш
// для планировщика, который пересчитывается после каждой отправки и при
// смене таймзоны. Так 15:00 в Europe/Moscow всегда приходит в 15:00 по
// Москве, а переход на летнее/зимнее время учитывается автоматически.
package reminders

import (
	"errors"
	"fmt"
	"time"
)

// LocalTime — время суток «на часах» пользователя, без даты и зоны.
type LocalTime struct {
	Hour   int
	Minute int
}

// ParseLocalTime разбирает строку вида "15:00".
func ParseLocalTime(s string) (LocalTime, error) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return LocalTime{}, fmt.Errorf("parse local time %q: %w", s, err)
	}

	return LocalTime{Hour: t.Hour(), Minute: t.Minute()}, nil
}

func (lt LocalTime) String() string { return fmt.Sprintf("%02d:%02d", lt.Hour, lt.Minute) }

// DaysMask — дни недели битовой маской. Бит 0 = понедельник … бит 6 = воскресенье.
type DaysMask uint8

const EveryDay DaysMask = 0b1111111 // 127

// ErrMaskOutOfRange — значение days_mask из БД не помещается в 7 бит.
var ErrMaskOutOfRange = errors.New("reminders: days mask out of range 0..127")

// DaysMaskFromDB приводит days_mask (smallint в БД) к DaysMask с проверкой диапазона.
func DaysMaskFromDB(v int16) (DaysMask, error) {
	if v < 0 || v > int16(EveryDay) {
		return 0, ErrMaskOutOfRange
	}

	return DaysMask(v), nil
}

// Has сообщает, включён ли день недели в маску.
func (m DaysMask) Has(d time.Weekday) bool {
	bit := (int(d) + 6) % 7 // Monday=0 … Sunday=6
	return m&(1<<bit) != 0
}

// ErrEmptyMask — в маске не выбран ни один день.
var ErrEmptyMask = errors.New("reminders: days mask is empty")

// NextFireAt возвращает ближайший момент (в UTC) строго после after,
// когда на часах в зоне loc будет lt, в один из дней маски.
//
// Краевые случаи перехода на летнее/зимнее время:
//   - время не существует (весной 02:30 пропускается) — сдвигаем вперёд
//     на длину скачка (02:30 → 03:30);
//   - время повторяется (осенью 02:30 бывает дважды) — берём первое вхождение.
func NextFireAt(lt LocalTime, loc *time.Location, mask DaysMask, after time.Time) (time.Time, error) {
	if loc == nil {
		return time.Time{}, errors.New("reminders: nil location")
	}

	if mask&EveryDay == 0 {
		return time.Time{}, ErrEmptyMask
	}

	start := after.In(loc)
	// 8 дней хватает, чтобы найти любой день недели; +1 на случай,
	// если сегодняшнее время уже прошло.
	for i := 0; i <= 8; i++ {
		day := time.Date(start.Year(), start.Month(), start.Day()+i, 12, 0, 0, 0, loc)
		if !mask.Has(day.Weekday()) {
			continue
		}

		t := resolveWallClock(day.Year(), day.Month(), day.Day(), lt, loc)
		if t.After(after) {
			return t.UTC(), nil
		}
	}
	// Недостижимо при непустой маске.
	return time.Time{}, errors.New("reminders: next fire time not found")
}

// At — момент, когда в день day (полночь UTC, как date из БД) на часах в зоне loc будет lt.
// Пропущенное и повторяющееся время обрабатывается как в NextFireAt.
func At(day time.Time, lt LocalTime, loc *time.Location) time.Time {
	return resolveWallClock(day.Year(), day.Month(), day.Day(), lt, loc).UTC()
}

// resolveWallClock переводит дату и время «на часах» в момент времени
// с детерминированной обработкой пропущенных и повторяющихся часов.
// time.Date для таких случаев результат не гарантирует, поэтому считаем сами.
func resolveWallClock(y int, mo time.Month, d int, lt LocalTime, loc *time.Location) time.Time {
	// Время на часах, записанное «как будто в UTC».
	wall := time.Date(y, mo, d, lt.Hour, lt.Minute, 0, 0, time.UTC)

	// Смещения зоны за сутки до и через сутки после: переходы реже раза в сутки.
	_, offBefore := wall.Add(-24 * time.Hour).In(loc).Zone()
	_, offAfter := wall.Add(24 * time.Hour).In(loc).Zone()

	var best time.Time

	for _, off := range []int{offBefore, offAfter} {
		inst := wall.Add(-time.Duration(off) * time.Second)
		if _, actual := inst.In(loc).Zone(); actual != off {
			continue // при таком смещении этих часов не бывает
		}

		if best.IsZero() || inst.Before(best) {
			best = inst // при повторе берём более раннее вхождение
		}
	}

	if !best.IsZero() {
		return best.In(loc)
	}
	// Пропущенное время: считаем по смещению до перехода, это даёт
	// сдвиг вперёд на длину скачка (02:30 CET → 03:30 CEST).
	return wall.Add(-time.Duration(offBefore) * time.Second).In(loc)
}

// MaxLateness — насколько можно опоздать с отправкой. После простоя сервиса
// напоминания старше этого порога не отправляются, а только пересчитываются,
// чтобы пользователь не получил пачку старых сообщений.
const MaxLateness = 2 * time.Hour

// ShouldSend сообщает, стоит ли отправлять напоминание, запланированное на
// fireAt, если сейчас now.
func ShouldSend(fireAt, now time.Time) bool {
	return !now.Before(fireAt) && now.Sub(fireAt) <= MaxLateness
}
