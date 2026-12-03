package diary

import (
	"math"
	"time"
)

// Пороги дней с обезболивающими в месяц (AAFP 2020) и с какого дня предупреждать. Без триптанов
// предупреждаем с 8 дней: ориентир клинических рекомендаций — не чаще 2 дней в неделю.
const (
	TriptanLimit       = 10
	AnalgesicLimit     = 15
	triptanWarnFrom    = TriptanLimit - 3
	analgesicWarnFrom  = 8
	defaultPillLimit   = TriptanLimit
	MedKindTriptan     = "triptan"
	MedKindPreventive  = "preventive"
	weekDays           = 7
	activeAttackWindow = 72 * time.Hour
)

// Date — локальная дата пользователя (полночь UTC, как хранит pgx тип date).
type Date = time.Time

// DayPain — приступ, сведённый к дате и силе.
type DayPain struct {
	Date      Date
	Intensity int
}

// DayIntake — приём лекарства, сведённый к дате и виду лекарства.
type DayIntake struct {
	Date Date
	Kind string
}

// DayLog — ответ на ежедневный вопрос; сон (часы) и стресс (0–3) — если на них ответили.
type DayLog struct {
	Date        Date
	HadHeadache bool
	SleepHours  *float64
	Stress      *int16
}

// Days — входные данные подсчётов за период.
type Days struct {
	Pains   []DayPain
	Intakes []DayIntake
	Logs    []DayLog
}

// PainByDay — максимальная сила боли по дням; дни «болела» из чек-ина без приступов — с силой -1
// (боль была, сила неизвестна).
func (d Days) PainByDay() map[Date]int {
	m := map[Date]int{}
	for _, p := range d.Pains {
		if v, ok := m[p.Date]; !ok || p.Intensity > v {
			m[p.Date] = p.Intensity
		}
	}

	for _, l := range d.Logs {
		if _, ok := m[l.Date]; l.HadHeadache && !ok {
			m[l.Date] = -1
		}
	}

	return m
}

// PainFreeDays — дни, когда в чек-ине ответили «не болела» и приступов не было.
func (d Days) PainFreeDays() map[Date]bool {
	pain := d.PainByDay()
	m := map[Date]bool{}

	for _, l := range d.Logs {
		if _, ok := pain[l.Date]; !l.HadHeadache && !ok {
			m[l.Date] = true
		}
	}

	return m
}

// PillDays — разные дни с обезболивающими в [from, to] и были ли среди них триптаны.
func (d Days) PillDays(from, to Date) (days map[Date]bool, triptan bool) {
	days = map[Date]bool{}

	for _, i := range d.Intakes {
		if i.Kind == MedKindPreventive || i.Date.Before(from) || i.Date.After(to) {
			continue
		}

		days[i.Date] = true

		if i.Kind == MedKindTriptan {
			triptan = true
		}
	}

	return days, triptan
}

// PillWarning — мягкое предупреждение о частоте обезболивающих; nil — предупреждать не о чем.
type PillWarning struct {
	Kind  string `json:"kind"`
	Days  int    `json:"days"`
	Limit int    `json:"limit"`
}

// WarnPills возвращает предупреждение: если были триптаны — с 7 дней из 10, иначе с 8 (порог 15).
func WarnPills(days int, triptan bool) *PillWarning {
	if triptan {
		if days >= triptanWarnFrom {
			return &PillWarning{Kind: "triptan", Days: days, Limit: TriptanLimit}
		}

		return nil
	}

	if days >= analgesicWarnFrom {
		return &PillWarning{Kind: "analgesic", Days: days, Limit: AnalgesicLimit}
	}

	return nil
}

// Streak — дней подряд без боли, считая назад от today (включительно) до since.
func Streak(pain map[Date]int, today, since Date) int {
	n := 0

	for day := today; !day.Before(since); day = day.AddDate(0, 0, -1) {
		if _, ok := pain[day]; ok {
			break
		}

		n++
	}

	return n
}

// BestStreak — самая длинная серия без боли с начала месяца today до today (не раньше since).
func BestStreak(pain map[Date]int, today, since Date) int {
	start := MonthStart(today)
	if since.After(start) {
		start = since
	}

	best, run := 0, 0

	for day := start; !day.After(today); day = day.AddDate(0, 0, 1) {
		if _, ok := pain[day]; ok {
			run = 0
		} else {
			run++
		}

		best = max(best, run)
	}

	return best
}

// MonthStart — первое число месяца даты.
func MonthStart(d Date) Date { return time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC) }

// MonthEnd — последнее число месяца даты.
func MonthEnd(d Date) Date { return MonthStart(d).AddDate(0, 1, -1) }

// WeekStart — понедельник недели даты.
func WeekStart(d Date) Date {
	offset := (int(d.Weekday()) + 6) % 7
	return d.AddDate(0, 0, -offset)
}

// WeekDay — день недели с максимальной силой (nil — боли не было или сила неизвестна).
type WeekDay struct {
	Date         string `json:"date"`
	MaxIntensity *int   `json:"max_intensity"`
}

// Week — пн–вс недели today.
func Week(pain map[Date]int, today Date) []WeekDay {
	out := make([]WeekDay, 0, weekDays)
	start := WeekStart(today)

	for i := range weekDays {
		day := start.AddDate(0, 0, i)
		w := WeekDay{Date: day.Format(time.DateOnly)}

		if v, ok := pain[day]; ok && v >= 0 {
			w.MaxIntensity = &v
		}

		out = append(out, w)
	}

	return out
}

// MonthSummary — итоги месяца для календаря.
type MonthSummary struct {
	PainDays     int          `json:"pain_days"`
	AvgIntensity *float64     `json:"avg_intensity"`
	MedDays      int          `json:"med_days"`
	Warning      *PillWarning `json:"warning"`
}

// Summarize — итоги за [from, to].
func Summarize(d Days, from, to Date) MonthSummary {
	var (
		s   MonthSummary
		sum int
		n   int
	)

	for day, v := range d.PainByDay() {
		if day.Before(from) || day.After(to) {
			continue
		}

		s.PainDays++

		if v >= 0 {
			sum += v
			n++
		}
	}

	if n > 0 {
		avg := Round1(float64(sum) / float64(n))
		s.AvgIntensity = &avg
	}

	pills, triptan := d.PillDays(from, to)
	s.MedDays = len(pills)
	s.Warning = WarnPills(s.MedDays, triptan)

	return s
}

// Round1 — округление до одного знака после запятой.
func Round1(v float64) float64 { return math.Round(v*10) / 10 }

// IsActive — приступ считается идущим на главной, если не закрыт и начат не раньше 72 ч назад.
func IsActive(started time.Time, ended *time.Time, now time.Time) bool {
	return ended == nil && now.Sub(started) <= activeAttackWindow
}
