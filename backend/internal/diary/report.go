package diary

import (
	"cmp"
	"slices"
	"time"
)

// Состояния дня в отчёте.
const (
	DayPainful = "pain"
	DayFree    = "free"
	DayUnknown = "none"
)

// averageFromDays — среднее на месяц показываем, только если дневник вёлся дольше месяца.
const averageFromDays = 32

// ReportDay — день на полосе отчёта.
type ReportDay struct {
	Date  string `json:"date"`
	State string `json:"state"`
	// Intensity — максимум боли за день; nil — боли не было или сила не записана.
	Intensity *int `json:"intensity"`
}

// ReportMonth — итоги календарного месяца внутри периода.
type ReportMonth struct {
	Month    string `json:"month"`
	PainDays int    `json:"pain_days"`
	MedDays  int    `json:"med_days"`
}

// ReportMed — обезболивающее за период: сколько принималось и как помогало по ответам через 2 часа.
type ReportMed struct {
	Medication string `json:"medication"`
	Days       int    `json:"days"`
	Intakes    int    `json:"intakes"`
	Helped     int    `json:"helped"`
	Partial    int    `json:"partial"`
	// Answered — на сколько приёмов есть ответ «помогло?».
	Answered int `json:"answered"`
}

// Report — отчёт врачу: одни и те же числа на экране, в PDF и на странице по ссылке.
type Report struct {
	Period string `json:"period"`
	// From — начало периода, но не раньше начала дневника.
	From string `json:"from"`
	To   string `json:"to"`
	Fill
	PainDays int `json:"pain_days"`
	// PainDaysPerMonth — в среднем на месяц; nil — дневник вёлся не дольше месяца.
	PainDaysPerMonth *float64 `json:"pain_days_per_month"`
	MedDays          int      `json:"med_days"`
	Attacks          int      `json:"attacks_count"`
	// AvgIntensity — среднее максимумов дней с болью.
	AvgIntensity *float64       `json:"avg_intensity"`
	Calendar     []ReportDay    `json:"calendar"`
	Months       []ReportMonth  `json:"months"`
	Medicines    []ReportMed    `json:"medicines"`
	TopTriggers  []TriggerCount `json:"top_triggers"`
}

// ComputeReport считает отчёт за период 1m, 3m или 1y.
func ComputeReport(in StatsInput, period string) (Report, error) {
	cur, _, err := PeriodWindow(in.Today, period)
	if err != nil {
		return Report{}, err
	}

	from := cur[0]
	if in.First.After(from) {
		from = in.First
	}

	out := reportBetween(in, from, cur[1])
	out.Period = period

	if covered, perMonth, _ := average(out.PainDays, cur, in.First, float64(periodMonths[period])); covered >= averageFromDays {
		out.PainDaysPerMonth = &perMonth
	}

	return out, nil
}

// ComputeWhole считает отчёт за всё время дневника, с in.First по сегодня.
func ComputeWhole(in StatsInput) Report { return reportBetween(in, in.First, in.Today) }

func reportBetween(in StatsInput, from, to Date) Report {
	d := in.days()
	pain, free := d.PainByDay(), d.PainFreeDays()
	pills, _ := d.PillDays(from, to)

	out := Report{
		From: from.Format(time.DateOnly), To: to.Format(time.DateOnly),
		Fill: fillOf(pain, free, from, to, in.First, in.Today), MedDays: len(pills),
		Medicines: reportMeds(in.Intakes, from, to), TopTriggers: top(in.Attacks, from, to),
	}
	out.PainDays, out.AvgIntensity = painIn(pain, from, to)

	for _, a := range in.Attacks {
		if !a.Date.After(to) && !a.Last.Before(from) {
			out.Attacks++
		}
	}

	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		out.Calendar = append(out.Calendar, reportDay(pain, free, day))
	}

	for m := MonthStart(from); !m.After(to); m = m.AddDate(0, 1, 0) {
		first, last := later(m, from), earlier(MonthEnd(m), to)
		days, _ := painIn(pain, first, last)
		meds, _ := d.PillDays(first, last)
		out.Months = append(out.Months, ReportMonth{Month: m.Format("2006-01"), PainDays: days, MedDays: len(meds)})
	}

	return out
}

func reportDay(pain map[Date]int, free map[Date]bool, day Date) ReportDay {
	out := ReportDay{Date: day.Format(time.DateOnly), State: DayUnknown}

	if v, hurts := pain[day]; hurts {
		out.State = DayPainful

		if v >= 0 {
			out.Intensity = &v
		}
	} else if free[day] {
		out.State = DayFree
	}

	return out
}

// reportMeds — обезболивающие за [from, to], чаще принимаемые первыми. Профилактика не входит.
func reportMeds(intakes []StatIntake, from, to Date) []ReportMed {
	by := map[string]*ReportMed{}
	days := map[string]map[Date]bool{}

	for _, i := range intakes {
		if i.Kind == MedKindPreventive || i.Date.Before(from) || i.Date.After(to) {
			continue
		}

		m := by[i.Medication]
		if m == nil {
			m = &ReportMed{Medication: i.Medication}
			by[i.Medication] = m
			days[i.Medication] = map[Date]bool{}
		}

		m.Intakes++
		days[i.Medication][i.Date] = true

		if i.Relief == nil {
			continue
		}

		m.Answered++

		switch *i.Relief {
		case "full":
			m.Helped++
		case "partial":
			m.Partial++
		}
	}

	out := make([]ReportMed, 0, len(by))

	for name, m := range by {
		m.Days = len(days[name])
		out = append(out, *m)
	}

	slices.SortFunc(out, func(a, b ReportMed) int {
		return cmp.Or(cmp.Compare(b.Intakes, a.Intakes), cmp.Compare(a.Medication, b.Medication))
	})

	return out
}

func later(a, b Date) Date {
	if a.After(b) {
		return a
	}

	return b
}

func earlier(a, b Date) Date {
	if a.Before(b) {
		return a
	}

	return b
}
