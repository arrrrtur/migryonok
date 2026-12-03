package diary

import (
	"slices"
	"strconv"
	"testing"
)

// painOn — дни с болью силы 5 на указанные даты.
func painOn(days ...string) map[Date]int {
	m := map[Date]int{}
	for _, d := range days {
		m[date(d)] = 5
	}

	return m
}

// spread — n дней с болью в месяце month (YYYY-MM), с 1-го числа подряд.
func spread(month string, n int) []string {
	out := make([]string, 0, n)
	for i := 1; i <= n; i++ {
		d := date(month+"-01").AddDate(0, 0, i-1)
		out = append(out, d.Format("2006-01-02"))
	}

	return out
}

func TestComputeCourseEffect(t *testing.T) {
	// Июль–сентябрь: 9 + 10 + 9 = 28 дней с болью; октябрь 5, ноябрь 3.
	var history []string
	for _, m := range []struct {
		month string
		n     int
	}{{"2026-07", 9}, {"2026-08", 10}, {"2026-09", 9}, {"2026-10", 5}, {"2026-11", 3}} {
		history = append(history, spread(m.month, m.n)...)
	}

	pain := painOn(history...)

	tests := []struct {
		name       string
		course     Course
		today      string
		first      string
		shown      bool
		before     *float64
		after      float64
		pct        *int
		bars       []string // label:pain_days, «|» — начало курса
		toReview   int
		courseDays int
	}{
		{
			name: "два месяца на курсе", course: Course{Started: date("2026-10-01")},
			today: "2026-11-30", first: "2026-06-01", shown: true,
			// 28 дней за 92 дня → 9,1; 8 дней за 61 день → 3,9; −57%.
			before: new(9.1), after: 3.9, pct: new(-57),
			bars:     []string{"июл:9", "авг:10", "сен:9", "|", "окт:5", "нояб:3"},
			toReview: 1, courseDays: 61,
		},
		{
			name: "меньше месяца на курсе", course: Course{Started: date("2026-11-10")},
			today: "2026-11-30", first: "2026-06-01", shown: false,
		},
		{
			name: "ровно месяц", course: Course{Started: date("2026-10-01")},
			today: "2026-10-31", first: "2026-06-01", shown: true,
			before: new(9.1), after: 4.8, pct: new(-47),
			bars:     []string{"июл:9", "авг:10", "сен:9", "|", "окт:5"},
			toReview: 2, courseDays: 31,
		},
		{
			name: "дневник до курса короче месяца", course: Course{Started: date("2026-10-01")},
			today: "2026-11-30", first: "2026-09-20", shown: true,
			before: nil, after: 3.9, pct: nil,
			bars:     []string{"сен:9", "|", "окт:5", "нояб:3"},
			toReview: 1, courseDays: 61,
		},
		{
			name: "дневник за полтора месяца до курса", course: Course{Started: date("2026-10-01")},
			today: "2026-11-30", first: "2026-08-15", shown: true,
			// 15.08–30.09: 0 + 9 = 9 дней за 47 дней → 5,7.
			before: new(5.7), after: 3.9, pct: new(-32),
			bars:     []string{"авг:10", "сен:9", "|", "окт:5", "нояб:3"},
			toReview: 1, courseDays: 61,
		},
		{
			name: "курс закончен", course: Course{Started: date("2026-08-01"), Ended: new(date("2026-09-30"))},
			today: "2026-11-30", first: "2026-01-01", shown: true,
			// До курса: май–июль, 9 дней за 92 дня → 2,9; на курсе 19 за 61 день → 9,3; рост.
			before: new(2.9), after: 9.3, pct: new(218),
			bars:     []string{"май:0", "июн:0", "июл:9", "|", "авг:10", "сен:9"},
			toReview: 0, courseDays: 61,
		},
		{
			name: "до курса не болела", course: Course{Started: date("2026-07-01")},
			today: "2026-11-30", first: "2026-01-01", shown: true,
			before: new(0.0), after: 7.1, pct: nil,
			bars:     []string{"апр:0", "май:0", "июн:0", "|", "июл:9", "авг:10", "сен:9", "окт:5", "нояб:3"},
			toReview: 0, courseDays: 153,
		},
		{
			name: "неполный последний месяц", course: Course{Started: date("2026-09-15")},
			today: "2026-11-30", first: "2026-01-01", shown: true,
			// Окна с 15-го: до курса 9 + 10 + 9 = 28 за 92 дня; на курсе 5 + 3 + 0 = 8 за 77 дней.
			before: new(9.1), after: 3.1, pct: new(-66),
			bars:     []string{"июн:9", "июл:10", "авг:9", "|", "сен:5", "окт:3", "нояб:0"},
			toReview: 1, courseDays: 77,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, ok := ComputeCourseEffect(pain, tt.course, date(tt.today), date(tt.first))
			if ok != tt.shown {
				t.Fatalf("shown = %v, want %v", ok, tt.shown)
			}

			if !ok {
				return
			}

			if !eqF(e.Before, tt.before) || e.After != tt.after {
				t.Errorf("before %v after %v, want %v %v", fp(e.Before), e.After, fp(tt.before), tt.after)
			}

			if !eqI(e.ChangePct, tt.pct) {
				t.Errorf("pct %v, want %v", ip(e.ChangePct), ip(tt.pct))
			}

			if got := barsStr(e.Bars); !slices.Equal(got, tt.bars) {
				t.Errorf("bars %v, want %v", got, tt.bars)
			}

			if e.MonthsToReview != tt.toReview || e.CourseDays != tt.courseDays {
				t.Errorf("toReview %d days %d, want %d %d", e.MonthsToReview, e.CourseDays, tt.toReview, tt.courseDays)
			}
		})
	}
}

func barsStr(bars []CourseBar) []string {
	var out []string

	split := false
	for _, b := range bars {
		if b.OnCourse && !split {
			out = append(out, "|")
			split = true
		}

		out = append(out, b.Label+":"+strconv.Itoa(b.PainDays))
	}

	return out
}

func eqF(a, b *float64) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }
func eqI(a, b *int) bool     { return a == nil && b == nil || a != nil && b != nil && *a == *b }

func fp(v *float64) any {
	if v == nil {
		return nil
	}

	return *v
}

func ip(v *int) any {
	if v == nil {
		return nil
	}

	return *v
}
