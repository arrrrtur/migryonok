package diary

import (
	"cmp"
	"errors"
	"slices"
	"time"
)

// Периоды экрана «Динамика» в месяцах.
var periodMonths = map[string]int{"1m": 1, "3m": 3, "1y": 12}

// ErrPeriod — неизвестный период.
var ErrPeriod = errors.New("diary: unknown period")

// chronicDays — порог «15 и больше дней с болью в месяц три месяца подряд».
const (
	chronicDays   = 15
	chronicMonths = 3
	topTriggers   = 5
	// minAverageDays — на меньшем сроке дневника «в среднем в месяц» не пересчитываем.
	minAverageDays = 28
)

var monthsShort = [...]string{"янв", "фев", "мар", "апр", "май", "июн", "июл", "авг", "сен", "окт", "нояб", "дек"}

// StatAttack — приступ для статистики: день начала, последний день боли, сила и названия триггеров.
// Дни с болью считаются по всей длительности, частоты триггеров и цикла — по дню начала.
type StatAttack struct {
	Date      Date
	Last      Date
	Intensity int
	Triggers  []string
	// Hour — час начала по часам пользователя.
	Hour int
	// Duration — длительность; nil — идёт или конец неизвестен.
	Duration *time.Duration
}

// StatIntake — приём для эффективности: «Суматриптан 50 мг» и ответ «помогло?».
type StatIntake struct {
	Date       Date
	Medication string
	Relief     *string
	// Kind — вид лекарства: дни с обезболивающими считаются без профилактики.
	Kind string
}

// StatsInput — данные за прошлый и текущий периоды.
type StatsInput struct {
	Attacks []StatAttack
	Logs    []DayLog
	Intakes []StatIntake
	Today   Date
	// First — первая дата дневника (регистрация или самая ранняя запись).
	First Date
	// TrackCycle — включено отслеживание цикла; CycleStarts — отметки начала месячных
	// в пределах CycleSpan текущего периода.
	TrackCycle  bool
	CycleStarts []Date
}

// Bar — столбец графика.
type Bar struct {
	Start        string   `json:"start"`
	Label        string   `json:"label"`
	PainDays     int      `json:"pain_days"`
	AvgIntensity *float64 `json:"avg_intensity"`
}

// TriggerCount — триггер и число приступов с ним.
type TriggerCount struct {
	Title string `json:"title"`
	Count int    `json:"count"`
}

// Effect — «помог X из Y» по лекарству.
type Effect struct {
	Medication string `json:"medication"`
	Helped     int    `json:"helped"`
	// Partial — ответы «Частично».
	Partial int `json:"partial"`
	Total   int `json:"total"`
}

// Stats — ответ GET /stats.
type Stats struct {
	Period string `json:"period"`
	From   string `json:"from"`
	To     string `json:"to"`
	// PainDaysPerMonth — в среднем на месяц; при CoveredDays < 28 — просто число дней с болью.
	PainDaysPerMonth float64 `json:"pain_days_per_month"`
	// CoveredDays — сколько дней периода дневник уже вёлся; Averaged — цифра пересчитана на месяц.
	CoveredDays         int            `json:"covered_days"`
	Averaged            bool           `json:"averaged"`
	PainDaysPerMonthPre *float64       `json:"pain_days_per_month_prev"`
	AvgIntensity        *float64       `json:"avg_intensity"`
	AvgIntensityPrev    *float64       `json:"avg_intensity_prev"`
	Bars                []Bar          `json:"bars"`
	BarUnit             string         `json:"bar_unit"`
	TopTriggers         []TriggerCount `json:"top_triggers"`
	Effectiveness       []Effect       `json:"effectiveness"`
	ChronicHint         bool           `json:"chronic_hint"`
	// Cycle — приступы около начала месячных; nil, если отслеживание цикла выключено.
	Cycle *CycleShare `json:"cycle,omitempty"`
}

// addMonths сдвигает дату на n месяцев, прижимая число к концу месяца (31 марта − 1 = 28 февраля).
func addMonths(d Date, n int) Date {
	first := time.Date(d.Year(), d.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()

	return first.AddDate(0, 0, min(d.Day(), last)-1)
}

// Window — окно периода: последние months месяцев до end включительно.
func Window(end Date, months int) (from, to Date) {
	return addMonths(end, -months).AddDate(0, 0, 1), end
}

// PeriodWindow — окна текущего и прошлого периода.
func PeriodWindow(today Date, period string) (cur, prev [2]Date, err error) {
	n, ok := periodMonths[period]
	if !ok {
		return cur, prev, ErrPeriod
	}

	cf, ct := Window(today, n)
	pf, pt := Window(cf.AddDate(0, 0, -1), n)

	return [2]Date{cf, ct}, [2]Date{pf, pt}, nil
}

func (in StatsInput) days() Days {
	d := Days{Logs: in.Logs}
	for _, a := range in.Attacks {
		d.AddAttack(a.Date, a.Last, in.Today, a.Intensity)
	}

	for _, i := range in.Intakes {
		d.Intakes = append(d.Intakes, DayIntake{Date: i.Date, Kind: i.Kind})
	}

	return d
}

// painIn — дни с болью и средняя сила в [from, to].
func painIn(pain map[Date]int, from, to Date) (days int, avg *float64) {
	sum, n := 0, 0

	for day, v := range pain {
		if day.Before(from) || day.After(to) {
			continue
		}

		days++

		if v >= 0 {
			sum += v
			n++
		}
	}

	if n > 0 {
		a := Round1(float64(sum) / float64(n))
		avg = &a
	}

	return days, avg
}

// ComputeStats считает экран «Динамика» за период 1m, 3m или 1y.
func ComputeStats(in StatsInput, period string) (Stats, error) {
	cur, prev, err := PeriodWindow(in.Today, period)
	if err != nil {
		return Stats{}, err
	}

	months := float64(periodMonths[period])
	pain := in.days().PainByDay()

	s := Stats{Period: period, From: cur[0].Format(time.DateOnly), To: cur[1].Format(time.DateOnly)}

	days, avg := painIn(pain, cur[0], cur[1])
	s.CoveredDays, s.PainDaysPerMonth, s.Averaged = average(days, cur, in.First, months)
	s.AvgIntensity = avg

	// Сравниваем, только если дневник вёлся весь прошлый период.
	if !in.First.After(prev[0]) {
		pd, pavg := painIn(pain, prev[0], prev[1])
		v := Round1(float64(pd) / months)
		s.PainDaysPerMonthPre = &v
		s.AvgIntensityPrev = pavg
	}

	s.BarUnit, s.Bars = bars(pain, cur[0], cur[1], period == "1y")
	s.TopTriggers = top(in.Attacks, cur[0], cur[1])
	s.Effectiveness = effects(in.Intakes, cur[0], cur[1])
	s.ChronicHint = chronic(pain, in.Today)

	if in.TrackCycle {
		share := CycleAttacks(attackDates(in.Attacks), in.CycleStarts, cur[0], cur[1])
		s.Cycle = &share
	}

	return s, nil
}

// average — дни с болью в среднем на месяц. Делим только на ту часть периода, когда дневник уже
// вёлся (с first): иначе две недели записей выглядят почти здоровым годом.
func average(painDays int, period [2]Date, first Date, months float64) (covered int, perMonth float64, averaged bool) {
	from := period[0]
	if first.After(from) {
		from = first
	}

	covered = max(daysIn(from, period[1]), 1)
	if covered < minAverageDays {
		return covered, float64(painDays), false
	}

	months *= float64(covered) / float64(daysIn(period[0], period[1]))

	return covered, Round1(float64(painDays) / months), true
}

func attackDates(attacks []StatAttack) []Date {
	out := make([]Date, 0, len(attacks))
	for _, a := range attacks {
		out = append(out, a.Date)
	}

	return out
}

func bars(pain map[Date]int, from, to Date, monthly bool) (string, []Bar) {
	var out []Bar

	unit := "week"
	start := WeekStart(from)
	next := func(d Date) Date { return d.AddDate(0, 0, 7) }

	if monthly {
		unit = "month"
		start = MonthStart(from)
		next = func(d Date) Date { return d.AddDate(0, 1, 0) }
	}

	for s := start; !s.After(to); s = next(s) {
		e := next(s).AddDate(0, 0, -1)
		days, avg := painIn(pain, s, e)

		labelDay := s
		if !monthly {
			labelDay = s.AddDate(0, 0, 3) // четверг: неделя относится к месяцу большинства дней
		}

		out = append(out, Bar{
			Start: s.Format(time.DateOnly), Label: monthsShort[labelDay.Month()-1], PainDays: days, AvgIntensity: avg,
		})
	}

	return unit, out
}

func top(attacks []StatAttack, from, to Date) []TriggerCount {
	counts := map[string]int{}

	for _, a := range attacks {
		if a.Date.Before(from) || a.Date.After(to) {
			continue
		}

		for _, t := range a.Triggers {
			counts[t]++
		}
	}

	out := make([]TriggerCount, 0, len(counts))
	for t, n := range counts {
		out = append(out, TriggerCount{Title: t, Count: n})
	}

	slices.SortFunc(out, func(a, b TriggerCount) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Title, b.Title))
	})

	return out[:min(len(out), topTriggers)]
}

func effects(intakes []StatIntake, from, to Date) []Effect {
	by := map[string]*Effect{}

	for _, i := range intakes {
		if i.Relief == nil || i.Date.Before(from) || i.Date.After(to) {
			continue
		}

		e := by[i.Medication]
		if e == nil {
			e = &Effect{Medication: i.Medication}
			by[i.Medication] = e
		}

		e.Total++

		switch *i.Relief {
		case "full":
			e.Helped++
		case "partial":
			e.Partial++
		}
	}

	out := make([]Effect, 0, len(by))
	for _, e := range by {
		out = append(out, *e)
	}

	slices.SortFunc(out, func(a, b Effect) int {
		return cmp.Or(cmp.Compare(b.Total, a.Total), cmp.Compare(a.Medication, b.Medication))
	})

	return out
}

// chronic — 15+ дней с болью в каждом из трёх последних полных календарных месяцев.
func chronic(pain map[Date]int, today Date) bool {
	for i := 1; i <= chronicMonths; i++ {
		m := MonthStart(addMonths(MonthStart(today), -i))
		if days, _ := painIn(pain, m, MonthEnd(m)); days < chronicDays {
			return false
		}
	}

	return true
}
