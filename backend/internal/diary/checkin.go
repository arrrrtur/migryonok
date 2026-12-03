package diary

// Вечерний чек-ин: пропущенные дни и ответы о сне.

const (
	// MinMissedDays — с какого числа пустых дней подряд бот спрашивает о них.
	MinMissedDays = 2
	// MaxMissedDays — насколько далеко назад спрашивать: про месяц отсутствия «всё было спокойно?»
	// уже не ответить честно.
	MaxMissedDays = 14
)

// MissedRange — серия дней без данных (known — дни с приступом или ответом чек-ина),
// которая заканчивается вчера относительно today. Серия не начинается раньше регистрации
// (registered), дня после уже спрошенных (askedThrough) и MaxMissedDays дней назад.
// ok = false, если в серии меньше MinMissedDays дней.
func MissedRange(known map[Date]bool, today, registered Date, askedThrough *Date) (from, to Date, ok bool) {
	floor := today.AddDate(0, 0, -MaxMissedDays)
	if registered.After(floor) {
		floor = registered
	}

	if askedThrough != nil && !askedThrough.Before(floor) {
		floor = askedThrough.AddDate(0, 0, 1)
	}

	to = today.AddDate(0, 0, -1)
	from = today

	for day := to; !day.Before(floor) && !known[day]; day = day.AddDate(0, 0, -1) {
		from = day
	}

	return from, to, DaysBetween(from, to) >= MinMissedDays
}

// DaysBetween — число дней от from до to включительно (0, если to раньше from).
func DaysBetween(from, to Date) int {
	if to.Before(from) {
		return 0
	}

	return int(to.Sub(from).Hours()/24) + 1
}

// SleepBucket — ответ «сколько спали» в чек-ине.
type SleepBucket string

const (
	SleepShort  SleepBucket = "lt6"  // меньше 6 ч
	SleepNormal SleepBucket = "6to8" // 6–8 ч
	SleepLong   SleepBucket = "gt8"  // больше 8 ч
)

// SleepBuckets — варианты ответа по порядку.
var SleepBuckets = []SleepBucket{SleepShort, SleepNormal, SleepLong}

// Hours — сколько часов записать в day_logs.sleep_hours: середина интервала.
func (b SleepBucket) Hours() (float64, bool) {
	switch b {
	case SleepShort:
		return 5, true
	case SleepNormal:
		return 7, true
	case SleepLong:
		return 9, true
	default:
		return 0, false
	}
}

// SleepBucketOf — интервал для записанных часов (обратно к Hours, годится и для точных часов).
func SleepBucketOf(hours float64) SleepBucket {
	switch {
	case hours < 6:
		return SleepShort
	case hours > 8:
		return SleepLong
	default:
		return SleepNormal
	}
}
