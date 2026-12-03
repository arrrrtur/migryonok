// Package report собирает PDF-отчёт для врача (ТЗ 4.6) в памяти.
package report

import (
	"bytes"
	_ "embed"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
)

//go:embed fonts/DejaVuSansCondensed.ttf
var fontRegular []byte

//go:embed fonts/DejaVuSansCondensed-Bold.ttf
var fontBold []byte

// Attack — строка таблицы приступов, уже по-русски.
type Attack struct {
	Date      string
	Start     string
	Duration  string
	Intensity int
	Zones     string
	Character string
	Triggers  string
	Meds      string
}

// MonthDays — дни с обезболивающими в месяце.
type MonthDays struct {
	Month string
	Days  int
}

// Data — содержимое отчёта.
type Data struct {
	Name      string
	Tz        string
	From, To  time.Time
	Generated time.Time
	Stats     diary.Stats
	PillDays  []MonthDays
	Attacks   []Attack
	Prep      Prep
}

const (
	font     = "DejaVu"
	margin   = 14.0
	pageW    = 210.0
	contentW = pageW - 2*margin
	lineH    = 5.0
)

// Disclaimer — подпись внизу отчёта и страницы врача.
const Disclaimer = "Отчёт составлен по записям пользователя в приложении «Мигрёнок». Приложение не является " +
	"медицинским изделием, не ставит диагнозов и не даёт рекомендаций по лечению."

// Build возвращает PDF. Ошибка — только при сбое генерации.
func Build(d Data) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(margin, margin, margin)
	pdf.SetAutoPageBreak(true, 16)
	pdf.AddUTF8FontFromBytes(font, "", fontRegular)
	pdf.AddUTF8FontFromBytes(font, "B", fontBold)
	pdf.SetTitle("Мигрёнок — дневник головной боли", true)
	pdf.SetCreator("Мигрёнок", true)
	pdf.SetFooterFunc(func() {
		pdf.SetY(-12)
		pdf.SetFont(font, "", 8)
		pdf.SetTextColor(120, 120, 120)
		pdf.CellFormat(0, 4, fmt.Sprintf("Мигрёнок · дневник головной боли · стр. %d", pdf.PageNo()), "", 0, "C", false, 0, "")
	})
	pdf.AddPage()

	heading(pdf, "Дневник головной боли", 16)
	text(pdf, "Пациент: "+nonEmpty(d.Name, "—"))
	text(pdf, fmt.Sprintf("Период: %s – %s (часовой пояс %s)", ruDate(d.From), ruDate(d.To), d.Tz))
	text(pdf, "Составлен: "+ruDate(d.Generated))
	pdf.Ln(3)

	for _, s := range Sections(d) {
		sectionBlock(pdf, s)
	}

	attacks(pdf, d.Attacks)

	pdf.Ln(4)
	pdf.SetFont(font, "", 8)
	pdf.SetTextColor(110, 110, 110)
	pdf.MultiCell(contentW, 4, Disclaimer, "", "L", false)

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("report: %w", err)
	}

	return buf.Bytes(), nil
}

func heading(pdf *fpdf.Fpdf, s string, size float64) {
	pdf.SetFont(font, "B", size)
	pdf.SetTextColor(20, 20, 20)
	pdf.CellFormat(0, size*0.5, s, "", 1, "L", false, 0, "")
	pdf.Ln(1.5)
}

func text(pdf *fpdf.Fpdf, s string) {
	pdf.SetFont(font, "", 10)
	pdf.SetTextColor(40, 40, 40)
	pdf.MultiCell(contentW, lineH, s, "", "L", false)
}

func section(pdf *fpdf.Fpdf, s string) {
	pdf.Ln(3)
	heading(pdf, s, 12)
}

func sectionBlock(pdf *fpdf.Fpdf, s Section) {
	section(pdf, s.Title)

	for _, l := range s.Lines {
		text(pdf, l)
	}

	for _, b := range s.Bullets {
		text(pdf, "• "+b)
	}

	if s.Note != "" {
		pdf.SetFont(font, "", 8)
		pdf.SetTextColor(110, 110, 110)
		pdf.MultiCell(contentW, 4, s.Note, "", "L", false)
	}
}

// Колонки таблицы приступов, мм.
var cols = []struct {
	title string
	w     float64
}{
	{"Дата", 17}, {"Начало", 13}, {"Длит.", 15}, {"Сила", 10}, {"Где", 34}, {"Характер", 25}, {"Триггеры", 30}, {"Лекарства", 38},
}

func attacks(pdf *fpdf.Fpdf, list []Attack) {
	section(pdf, "Приступы")

	if len(list) == 0 {
		text(pdf, "За период записей нет.")
		return
	}

	header := func() {
		pdf.SetFont(font, "B", 8)
		pdf.SetFillColor(238, 236, 246)

		for _, c := range cols {
			pdf.CellFormat(c.w, 6, c.title, "1", 0, "L", true, 0, "")
		}

		pdf.Ln(-1)
	}
	header()

	pdf.SetFont(font, "", 8)

	for _, a := range list {
		cells := []string{a.Date, a.Start, a.Duration, strconv.Itoa(a.Intensity), a.Zones, a.Character, a.Triggers, a.Meds}

		h := 0.0
		for i, c := range cells {
			h = max(h, float64(len(pdf.SplitText(c, cols[i].w-2)))*4)
		}

		h = max(h, 5)

		if pdf.GetY()+h > 297-18 {
			pdf.AddPage()
			header()
			pdf.SetFont(font, "", 8)
		}

		x, y := pdf.GetX(), pdf.GetY()
		for i, c := range cells {
			pdf.Rect(x, y, cols[i].w, h, "D")
			pdf.SetXY(x+1, y+0.5)
			pdf.MultiCell(cols[i].w-2, 4, c, "", "L", false)
			x += cols[i].w
		}

		pdf.SetXY(margin, y+h)
	}
}

func itoa(v int) string { return strconv.Itoa(v) }

func num(v float64) string { return strings.Replace(strconv.FormatFloat(v, 'f', 1, 64), ".", ",", 1) }

func optNum(v *float64) string {
	if v == nil {
		return "—"
	}

	return num(*v)
}

func nonEmpty(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}

	return s
}

var monthsGen = [...]string{"января", "февраля", "марта", "апреля", "мая", "июня", "июля", "августа", "сентября", "октября", "ноября", "декабря"}

func ruDate(t time.Time) string {
	return fmt.Sprintf("%d %s %d", t.Day(), monthsGen[t.Month()-1], t.Year())
}
