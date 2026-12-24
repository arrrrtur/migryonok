package report

import (
	"fmt"
	"time"
)

// Prep — подготовка к приёму: MIDAS, дата приёма и вопросы к врачу.
type Prep struct {
	Midas     *MidasScore
	MidasPrev *MidasScore
	// VisitAt — момент приёма в зоне приёма; nil — дата не указана.
	VisitAt   *time.Time
	Questions []string
}

// MidasScore — балл MIDAS и локальная дата прохождения.
type MidasScore struct {
	Score int
	Date  time.Time
}

// Empty — показывать блок «К приёму» не нужно.
func (p Prep) Empty() bool {
	return p.Midas == nil && p.VisitAt == nil && len(p.Questions) == 0
}

// Section — блок отчёта: заголовок и строки. Одинаков для PDF и страницы врача.
type Section struct {
	Title string
	Lines []string
	// Bullets — пункты списка после строк (вопросы к врачу).
	Bullets []string
	Note    string
}

// Sections — текстовые блоки отчёта до таблицы приступов, в порядке вывода.
// Пустые блоки пропускаются.
func Sections(d Data) []Section {
	out := []Section{summarySection(d)}

	if !d.Prep.Empty() {
		out = append(out, prepSection(d.Prep))
	}

	if len(d.PillDays) > 0 {
		s := Section{Title: "Дни с обезболивающими"}
		for _, m := range d.PillDays {
			s.Lines = append(s.Lines, fmt.Sprintf("%s: %d", m.Month, m.Days))
		}

		out = append(out, s)
	}

	if len(d.Stats.TopTriggers) > 0 {
		s := Section{Title: "Чаще всего перед болью"}
		for _, t := range d.Stats.TopTriggers {
			s.Lines = append(s.Lines, fmt.Sprintf("%s — %d", t.Title, t.Count))
		}

		out = append(out, s)
	}

	if len(d.Stats.Effectiveness) > 0 {
		s := Section{Title: "Эффект лекарств (ответ «помогло?» через 2 часа)"}

		for _, e := range d.Stats.Effectiveness {
			line := fmt.Sprintf("%s — помог %d из %d", e.Medication, e.Helped, e.Total)
			if e.Partial > 0 {
				line += fmt.Sprintf(", частично %d", e.Partial)
			}

			s.Lines = append(s.Lines, line)
		}

		out = append(out, s)
	}

	return out
}

func summarySection(d Data) Section {
	s := d.Stats

	sec := Section{Title: "Итоги периода"}
	if s.Averaged {
		sec.Lines = append(sec.Lines, "Дней с болью в месяц (в среднем): "+num(s.PainDaysPerMonth))
	} else {
		sec.Lines = append(sec.Lines, fmt.Sprintf("Дней с болью: %s за %d дн. дневника", num(s.PainDaysPerMonth), s.CoveredDays))
	}

	if s.PainDaysPerMonthPre != nil {
		sec.Lines = append(sec.Lines, "  за предыдущий такой же период: "+num(*s.PainDaysPerMonthPre))
	}

	sec.Lines = append(sec.Lines, "Средняя сила боли (0–10): "+optNum(s.AvgIntensity))

	if s.AvgIntensityPrev != nil {
		sec.Lines = append(sec.Lines, "  за предыдущий такой же период: "+num(*s.AvgIntensityPrev))
	}

	sec.Lines = append(sec.Lines, fmt.Sprintf("Приступов в отчёте: %d", len(d.Attacks)))

	return sec
}

func prepSection(p Prep) Section {
	sec := Section{Title: "К приёму"}

	if p.VisitAt != nil {
		sec.Lines = append(sec.Lines, "Приём: "+ruDate(*p.VisitAt)+", "+p.VisitAt.Format("15:04"))
	}

	if p.Midas != nil {
		sec.Lines = append(sec.Lines, fmt.Sprintf("MIDAS: %s (%s)", Points(p.Midas.Score), ruDate(p.Midas.Date)))
		if p.MidasPrev != nil {
			sec.Lines = append(sec.Lines, fmt.Sprintf("  прошлый результат: %s (%s)", Points(p.MidasPrev.Score), ruDate(p.MidasPrev.Date)))
		}

		sec.Note = "MIDAS — сумма дней, потерянных из-за головной боли за 3 месяца, по ответам пациента."
	}

	if len(p.Questions) > 0 {
		sec.Lines = append(sec.Lines, "Вопросы к врачу:")
		sec.Bullets = p.Questions
	}

	return sec
}

// Points — «1 балл», «3 балла», «14 баллов».
func Points(n int) string {
	return fmt.Sprintf("%d %s", n, plural(n, "балл", "балла", "баллов"))
}

func plural(n int, one, few, many string) string {
	switch a, b := n%100, n%10; {
	case a > 10 && a < 20:
		return many
	case b == 1:
		return one
	case b > 1 && b < 5:
		return few
	default:
		return many
	}
}
