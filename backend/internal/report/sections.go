package report

import (
	"fmt"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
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

// Number — крупное число итогов с подписью.
type Number struct {
	Value string
	Label string
	// Note — уточнение под подписью.
	Note string
}

// Numbers — четыре главных числа отчёта.
func Numbers(r diary.Report) []Number {
	pain := Number{
		Value: itoa(r.PainDays), Label: plural(r.PainDays, "день с болью", "дня с болью", "дней с болью"),
	}
	if r.PainDaysPerMonth != nil {
		pain.Note = "в среднем " + num(*r.PainDaysPerMonth) + " в месяц"
	}

	return []Number{
		pain,
		{Value: itoa(r.MedDays), Label: plural(r.MedDays, "день с обезболивающим", "дня с обезболивающим", "дней с обезболивающим")},
		{Value: itoa(r.Attacks), Label: plural(r.Attacks, "приступ", "приступа", "приступов")},
		{Value: optNum(r.AvgIntensity), Label: "средний максимум боли из 10"},
	}
}

// FillLine — «Заполнено 70 из 91 дня».
func FillLine(r diary.Report) string {
	return fmt.Sprintf("Заполнено %d из %d %s.", r.Filled, r.Days, plural(r.Days, "дня", "дней", "дней"))
}

const medsTitle = "Обезболивающие (ответ «помогло?» через 2 часа)"

// MedHead — заголовки таблицы лекарств.
var MedHead = []string{"Лекарство", "Дней", "Приёмов", "Помогло", "Частично", "Не помогло"}

// MedRows — строки таблицы лекарств.
func MedRows(r diary.Report) [][]string {
	out := make([][]string, 0, len(r.Medicines))

	for _, m := range r.Medicines {
		row := []string{m.Medication, itoa(m.Days), itoa(m.Intakes), "—", "—", "—"}
		if m.Answered > 0 {
			row[3], row[4], row[5] = itoa(m.Helped), itoa(m.Partial), itoa(m.Answered-m.Helped-m.Partial)
		}

		out = append(out, row)
	}

	return out
}

// triggersSection — частые триггеры; без строк, если их не отмечали.
func triggersSection(r diary.Report) Section {
	s := Section{Title: "Чаще всего перед болью"}
	for _, t := range r.TopTriggers {
		s.Lines = append(s.Lines, fmt.Sprintf("%s: %d из %d", t.Title, t.Count, r.Attacks))
	}

	return s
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
