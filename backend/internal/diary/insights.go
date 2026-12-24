package diary

import (
	"time"
)

const (
	// insightMonths — столько календарных месяцев на графике «Выводов», вместе с текущим.
	insightMonths = 12
	// recentMonths — за сколько месяцев считаются триггеры, время начала и эффект лекарств.
	recentMonths = 3
	// compareFromDay — раньше этого числа текущий месяц сравнивать не с чем.
	compareFromDay = 7
)

// Fill — заполненность дневника: сколько дней из Days известно, была ли боль.
type Fill struct {
	Days   int `json:"days"`
	Filled int `json:"filled_days"`
}

// enough — заполнено не меньше двух третей: по таким отрезкам можно судить, реже болело или чаще.
func (f Fill) enough() bool { return f.Days > 0 && f.Filled*3 >= f.Days*2 }

// Filled считает заполненные дни в [from, to] с начала дневника first по сегодня. Сегодняшний
// день без записи — ещё не пропуск.
func (d Days) Filled(from, to, first, today Date) Fill {
	return fillOf(d.PainByDay(), d.PainFreeDays(), from, to, first, today)
}

func fillOf(pain map[Date]int, free map[Date]bool, from, to, first, today Date) Fill {
	if first.After(from) {
		from = first
	}

	if today.Before(to) {
		to = today
	}

	var f Fill

	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		_, hurts := pain[day]
		known := hurts || free[day]

		if known {
			f.Filled++
		}

		if known || !day.Equal(today) {
			f.Days++
		}
	}

	return f
}

// InsightMonth — итоги календарного месяца; у текущего и первого — только часть месяца в дневнике.
type InsightMonth struct {
	Month string `json:"month"`
	Fill
	// Full — дневник вёлся весь месяц.
	Full         bool     `json:"full"`
	PainDays     int      `json:"pain_days"`
	MedDays      int      `json:"med_days"`
	Attacks      int      `json:"attacks"`
	AvgIntensity *float64 `json:"avg_intensity"`
	// AvgDurationMin — средняя длительность приступов с известным концом, минуты.
	AvgDurationMin *int `json:"avg_duration_min"`
}

// Span — отрезок дневника для сравнения.
type Span struct {
	From string `json:"from"`
	To   string `json:"to"`
	Fill
	PainDays int `json:"pain_days"`
}

// Comparison — дни с болью в двух соседних месяцах за одинаковые числа.
type Comparison struct {
	Cur  Span `json:"cur"`
	Prev Span `json:"prev"`
	// Reliable — в обоих отрезках заполнено достаточно дней, чтобы сказать «реже» или «чаще».
	Reliable bool `json:"reliable"`
}

// DayParts — сколько приступов началось утром (5–12), днём (12–17), вечером (17–23) и ночью.
type DayParts struct {
	Morning int `json:"morning"`
	Day     int `json:"day"`
	Evening int `json:"evening"`
	Night   int `json:"night"`
}

// Insights — ответ GET /insights.
type Insights struct {
	// Comparison — nil, если дневник не вёлся весь прошлый отрезок.
	Comparison *Comparison `json:"comparison"`
	// Months — по порядку, последний — текущий.
	Months []InsightMonth `json:"months"`
	// Attacks, DayParts, TopTriggers, Effectiveness и Cycle — за последние 3 месяца.
	Attacks       int            `json:"attacks"`
	DayParts      DayParts       `json:"day_parts"`
	TopTriggers   []TriggerCount `json:"top_triggers"`
	Effectiveness []Effect       `json:"effectiveness"`
	ChronicHint   bool           `json:"chronic_hint"`
	Cycle         *CycleShare    `json:"cycle,omitempty"`
}

// InsightsFrom — с какой даты нужны данные для «Выводов».
func InsightsFrom(today Date) Date { return MonthStart(today).AddDate(0, 1-insightMonths, 0) }

// RecentWindow — последние 3 месяца: период триггеров, времени начала, эффекта и цикла.
func RecentWindow(today Date) (from, to Date) { return Window(today, recentMonths) }

// ComputeInsights считает экран «Выводы».
func ComputeInsights(in StatsInput) Insights {
	d := in.days()
	pain, free := d.PainByDay(), d.PainFreeDays()
	from, to := RecentWindow(in.Today)

	out := Insights{
		Comparison:    compare(pain, free, in.First, in.Today),
		TopTriggers:   top(in.Attacks, from, to),
		Effectiveness: effects(in.Intakes, from, to),
		ChronicHint:   chronic(pain, in.Today),
	}

	for m := InsightsFrom(in.Today); !m.After(in.Today); m = m.AddDate(0, 1, 0) {
		if !MonthEnd(m).Before(in.First) {
			out.Months = append(out.Months, insightMonth(in, d, pain, free, m))
		}
	}

	for _, a := range in.Attacks {
		if a.Date.Before(from) || a.Date.After(to) {
			continue
		}

		out.Attacks++
		out.DayParts.add(a.Hour)
	}

	if in.TrackCycle {
		share := CycleAttacks(attackDates(in.Attacks), in.CycleStarts, from, to)
		out.Cycle = &share
	}

	return out
}

func (p *DayParts) add(hour int) {
	switch {
	case hour >= 5 && hour < 12:
		p.Morning++
	case hour >= 12 && hour < 17:
		p.Day++
	case hour >= 17 && hour < 23:
		p.Evening++
	default:
		p.Night++
	}
}

func insightMonth(in StatsInput, d Days, pain map[Date]int, free map[Date]bool, m Date) InsightMonth {
	end := MonthEnd(m)
	pills, _ := d.PillDays(m, end)

	out := InsightMonth{
		Month: m.Format("2006-01"), Fill: fillOf(pain, free, m, end, in.First, in.Today),
		Full: !in.First.After(m) && !in.Today.Before(end), MedDays: len(pills),
	}
	out.PainDays, out.AvgIntensity = painIn(pain, m, end)

	var (
		sum   time.Duration
		known int
	)

	for _, a := range in.Attacks {
		if a.Date.Before(m) || a.Date.After(end) {
			continue
		}

		out.Attacks++

		if a.Duration != nil {
			sum += *a.Duration
			known++
		}
	}

	if known > 0 {
		avg := int((sum / time.Duration(known)).Round(time.Minute).Minutes())
		out.AvgDurationMin = &avg
	}

	return out
}

// compare сравнивает начало текущего месяца по сегодня с теми же числами прошлого, а в первые дни
// месяца — два последних полных месяца. nil — дневник не вёлся весь прошлый отрезок.
func compare(pain map[Date]int, free map[Date]bool, first, today Date) *Comparison {
	curFrom, curTo := MonthStart(today), today
	prevFrom := curFrom.AddDate(0, -1, 0)
	prevTo := addMonths(today, -1)

	if today.Day() < compareFromDay {
		curFrom, curTo = prevFrom, MonthEnd(prevFrom)
		prevFrom = curFrom.AddDate(0, -1, 0)
		prevTo = MonthEnd(prevFrom)
	}

	if first.After(prevFrom) {
		return nil
	}

	span := func(from, to Date) Span {
		days, _ := painIn(pain, from, to)

		return Span{
			From: from.Format(time.DateOnly), To: to.Format(time.DateOnly), PainDays: days,
			Fill: fillOf(pain, free, from, to, first, today),
		}
	}

	c := Comparison{Cur: span(curFrom, curTo), Prev: span(prevFrom, prevTo)}
	c.Reliable = c.Cur.enough() && c.Prev.enough()

	return &c
}
