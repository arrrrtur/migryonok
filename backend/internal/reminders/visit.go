package reminders

import (
	"errors"
	"time"
)

// VisitPrepDays — за сколько календарных дней до приёма напоминать собрать отчёт.
const VisitPrepDays = 3

// VisitPrepAt возвращает момент (UTC) напоминания перед приёмом visitAt: за VisitPrepDays
// календарных дней в то же время «на часах» в зоне приёма loc. Переходы на летнее и зимнее
// время обрабатываются как у регулярных напоминаний. ok = false, если момент уже не позже now:
// тогда напоминание не создаём.
func VisitPrepAt(visitAt time.Time, loc *time.Location, now time.Time) (at time.Time, ok bool, err error) {
	if loc == nil {
		return time.Time{}, false, errors.New("reminders: nil location")
	}

	v := visitAt.In(loc)
	lt := LocalTime{Hour: v.Hour(), Minute: v.Minute()}
	day := time.Date(v.Year(), v.Month(), v.Day()-VisitPrepDays, 12, 0, 0, 0, loc)
	at = resolveWallClock(day.Year(), day.Month(), day.Day(), lt, loc).UTC()

	return at, at.After(now), nil
}
