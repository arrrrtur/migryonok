package diary

import (
	"math"
	"time"
)

// «Было — стало» для курса профилактики. Ответом на профилактику считают снижение дней с
// головной болью на 50% (для анти-CGRP и ботокса иногда 30%) через 3 месяца, поэтому
// сравниваем дни с болью в месяц до курса и на курсе. Вердикт «помогает» не выносим.

const (
	courseBaselineMonths = 3  // исходный период — 3 месяца до старта
	courseReviewMonths   = 3  // эффект обычно оценивают с врачом через 3 месяца
	daysPerMonth         = 30 // «в месяц» для периодов разной длины
)

// Course — даты курса профилактики (локальные).
type Course struct {
	Started Date
	Ended   *Date
}

// CourseBar — столбец месячного окна от даты старта: до курса или на курсе.
type CourseBar struct {
	Start        string   `json:"start"`
	Label        string   `json:"label"`
	PainDays     int      `json:"pain_days"`
	AvgIntensity *float64 `json:"avg_intensity"`
	OnCourse     bool     `json:"on_course"`
	// Partial — окно ещё не закончилось (последний месяц курса).
	Partial bool `json:"partial"`
}

// CourseEffect — карточка «было — стало».
type CourseEffect struct {
	// CourseDays — дней на курсе, включая сегодня или день окончания.
	CourseDays int `json:"course_days"`
	// Before — дней с болью в месяц до курса; nil, если дневник до курса вёлся меньше месяца.
	Before *float64 `json:"before_per_month"`
	After  float64  `json:"after_per_month"`
	// ChangePct — изменение в процентах (отрицательное — дней с болью стало меньше);
	// nil без исходного периода или если до курса дней с болью не было.
	ChangePct *int        `json:"change_pct"`
	Bars      []CourseBar `json:"bars"`
	// MonthsToReview — сколько примерно месяцев осталось до 3 месяцев курса; 0 — уже прошло
	// или курс закончен.
	MonthsToReview int `json:"months_to_review"`
}

// ComputeCourseEffect считает «было — стало» по дням с болью pain (как PainByDay).
// first — первая дата дневника. ok = false, если на курсе не прошёл месяц.
func ComputeCourseEffect(pain map[Date]int, c Course, today, first Date) (CourseEffect, bool) {
	end := today
	if c.Ended != nil && c.Ended.Before(today) {
		end = *c.Ended
	}

	if end.Before(addMonths(c.Started, 1).AddDate(0, 0, -1)) {
		return CourseEffect{}, false
	}

	afterLen := daysIn(c.Started, end)
	afterDays, _ := painIn(pain, c.Started, end)
	after := perMonth(afterDays, afterLen)

	e := CourseEffect{CourseDays: afterLen, After: Round1(after)}

	baseFrom := addMonths(c.Started, -courseBaselineMonths)
	if first.After(baseFrom) {
		baseFrom = first
	}

	if !baseFrom.After(addMonths(c.Started, -1)) {
		baseTo := c.Started.AddDate(0, 0, -1)
		beforeDays, _ := painIn(pain, baseFrom, baseTo)
		before := perMonth(beforeDays, daysIn(baseFrom, baseTo))

		b := Round1(before)
		e.Before = &b

		if before > 0 {
			pct := int(math.Round((after - before) / before * 100))
			e.ChangePct = &pct
		}
	}

	e.Bars = courseBars(pain, c.Started, end, first)

	if c.Ended == nil {
		if review := addMonths(c.Started, courseReviewMonths); today.Before(review) {
			e.MonthsToReview = max(1, int(math.Round(float64(daysIn(today, review)-1)/daysPerMonth)))
		}
	}

	return e, true
}

// courseBars — месячные окна от даты старта: три до курса (не раньше начала дневника) и все
// на курсе до end; последнее окно может быть неполным.
func courseBars(pain map[Date]int, started, end, first Date) []CourseBar {
	var out []CourseBar

	for k := -courseBaselineMonths; ; k++ {
		from := addMonths(started, k)
		if from.After(end) {
			break
		}

		to := addMonths(started, k+1).AddDate(0, 0, -1)
		if to.Before(first) {
			continue
		}

		partial := to.After(end)
		if partial {
			to = end
		}

		days, avg := painIn(pain, from, to)
		out = append(out, CourseBar{
			Start: from.Format(time.DateOnly), Label: monthsShort[from.Month()-1],
			PainDays: days, AvgIntensity: avg, OnCourse: k >= 0, Partial: partial,
		})
	}

	return out
}

// daysIn — длина периода [from, to] в днях включительно.
func daysIn(from, to Date) int { return int(to.Sub(from).Hours()/24) + 1 }

func perMonth(days, length int) float64 { return float64(days) * daysPerMonth / float64(length) }

// CourseDataFrom — с какой даты нужны данные дневника для курса, начатого started.
func CourseDataFrom(started Date) Date { return addMonths(started, -courseBaselineMonths) }
