package httpapi

import (
	"context"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/report"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

const (
	csvDate = "02.01.2006"
	csvTime = "15:04"
)

func (s *Server) reportTables(ctx context.Context, u db.User, period string) ([]report.File, error) {
	q := db.New(s.Pool)

	rep, err := s.computeReport(ctx, q, u, period)
	if err != nil {
		return nil, err
	}

	return s.tables(ctx, q, u, rep)
}

// tables — приступы, приёмы и дни отчёта тремя таблицами. Время — по часам пользователя в момент
// записи, как в дневнике.
func (s *Server) tables(ctx context.Context, q *db.Queries, u db.User, rep diary.Report) ([]report.File, error) {
	attacks, triggers, err := reportAttacks(ctx, q, u.ID, rep)
	if err != nil {
		return nil, err
	}

	from, to := dateOnly(rep.From), dateOnly(rep.To)

	intakes, err := q.ReportIntakes(ctx, db.ReportIntakesParams{UserID: u.ID, FromDate: from, ToDate: to})
	if err != nil {
		return nil, err
	}

	days, err := loadDays(ctx, q, u.ID, from, to, to)
	if err != nil {
		return nil, err
	}

	tables := []struct {
		name   string
		header []string
		rows   [][]string
	}{
		{"pristupy", attackHeader, attackRows(attacks, triggers)},
		{"lekarstva", intakeHeader, intakeRows(intakes)},
		{"dni", dayHeader, dayRows(rep, days)},
	}

	files := make([]report.File, len(tables))

	for i, t := range tables {
		data, err := report.CSV(t.header, t.rows)
		if err != nil {
			return nil, err
		}

		files[i] = report.File{Name: "migryonok-" + t.name + "-" + s.localToday(u) + ".csv", Data: data}
	}

	return files, nil
}

var attackHeader = []string{
	"Дата", "Начало", "Дата конца", "Конец", "Длительность, ч", "Максимум боли", "Замеры", "Где", "Характер",
	"Симптомы", "Мешала делам", "Что было до", "Лекарства", "Заметка", "Часовой пояс",
}

func attackRows(attacks []attackJSON, triggers map[int64][]string) [][]string {
	rows := make([][]string, 0, len(attacks))

	for _, a := range attacks {
		loc := loadLocation(a.Tz)
		start := a.StartedAt.In(loc)

		endDate, endTime, hours := "", "идёт", ""

		switch {
		case a.EndUnknown:
			endTime = "не отмечен"
		case a.EndedAt != nil:
			end := a.EndedAt.In(loc)
			endDate, endTime = end.Format(csvDate), end.Format(csvTime)
			hours = report.Num(math.Round(a.EndedAt.Sub(a.StartedAt).Hours()*10) / 10)
		}

		points := make([]string, len(a.Readings))
		for i, p := range a.Readings {
			points[i] = p.At.In(loc).Format(csvTime) + " " + strconv.Itoa(p.Intensity)
		}

		impact := ""
		if a.Impact != nil {
			impact = report.ImpactNames[*a.Impact]
		}

		rows = append(rows, []string{
			start.Format(csvDate), start.Format(csvTime), endDate, endTime, hours, strconv.Itoa(int(a.Intensity)),
			strings.Join(points, ", "), zoneText(a.Zones), names(a.Character, report.CharacterNames),
			names(a.Symptoms, report.SymptomNames), impact, strings.Join(triggers[a.ID], ", "), medsText(a.Intakes),
			a.Note, a.Tz,
		})
	}

	return rows
}

var intakeHeader = []string{"Дата", "Время", "Лекарство", "Доза", "Количество", "Профилактика", "Помогло", "Приступ начался", "Часовой пояс"}

func intakeRows(intakes []db.ReportIntakesRow) [][]string {
	rows := make([][]string, 0, len(intakes))

	for _, i := range intakes {
		loc := loadLocation(i.Tz)
		at := i.TakenAt.In(loc)

		relief, attack := "", ""
		if i.Relief != nil {
			relief = report.ReliefNames[*i.Relief]
		}

		if i.AttackStartedAt != nil {
			attack = i.AttackStartedAt.In(loc).Format(csvDate + " " + csvTime)
		}

		rows = append(rows, []string{
			at.Format(csvDate), at.Format(csvTime), i.Name, i.Dose, strconv.Itoa(int(i.Qty)),
			yesNo(i.Kind == diary.MedKindPreventive), relief, attack, i.Tz,
		})
	}

	return rows
}

var (
	dayHeader = []string{"Дата", "День", "Максимум боли", "Обезболивающее", "Сон, ч", "Стресс"}
	dayStates = map[string]string{diary.DayPainful: "боль", diary.DayFree: "без боли", diary.DayUnknown: "нет записи"}
	stressBy  = map[int16]string{1: "низкий", 2: "средний", 3: "высокий"}
)

func dayRows(rep diary.Report, d diary.Days) [][]string {
	pills, _ := d.PillDays(dateOnly(rep.From), dateOnly(rep.To))
	logs := make(map[string]diary.DayLog, len(d.Logs))

	for _, l := range d.Logs {
		logs[l.Date.Format(time.DateOnly)] = l
	}

	rows := make([][]string, 0, len(rep.Calendar))

	for _, day := range rep.Calendar {
		date := dateOnly(day.Date)

		pain, sleep, stress := "", "", ""
		if day.Intensity != nil {
			pain = strconv.Itoa(*day.Intensity)
		}

		l := logs[day.Date]
		if l.SleepHours != nil {
			sleep = report.Num(*l.SleepHours)
		}

		if l.Stress != nil {
			stress = stressBy[*l.Stress]
		}

		rows = append(rows, []string{date.Format(csvDate), dayStates[day.State], pain, yesNo(pills[date]), sleep, stress})
	}

	return rows
}

func yesNo(v bool) string {
	if v {
		return "да"
	}

	return "нет"
}
