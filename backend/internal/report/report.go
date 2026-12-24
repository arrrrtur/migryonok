// Package report собирает отчёт врачу: PDF, страницу по ссылке и таблицы CSV.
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

// Data — содержимое отчёта.
type Data struct {
	Name      string
	Tz        string
	Generated time.Time
	// Report — итоги, полоса дней и лекарства: те же, что на экране приложения.
	Report  diary.Report
	Attacks []Attack
	Prep    Prep
}

// Period — «25 сентября 2026 – 24 декабря 2026 (часовой пояс Europe/Moscow)».
func (d Data) Period() string {
	return fmt.Sprintf("%s – %s (часовой пояс %s)", isoDate(d.Report.From), isoDate(d.Report.To), d.Tz)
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
	text(pdf, "Период: "+d.Period())
	text(pdf, "Составлен: "+ruDate(d.Generated)+". "+FillLine(d.Report))
	pdf.Ln(3)

	numbers(pdf, Numbers(d.Report))
	strip(pdf, d.Report)

	if !d.Prep.Empty() {
		sectionBlock(pdf, prepSection(d.Prep))
	}

	if meds := MedRows(d.Report); len(meds) > 0 {
		section(pdf, medsTitle)
		medsTable(pdf, meds)
	}

	if s := triggersSection(d.Report); len(s.Lines) > 0 {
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

// Высоты таблицы и нижняя граница страницы, мм.
const (
	headH      = 6.0
	cellLineH  = 4.0
	minRowH    = 5.0
	pageBottom = 297.0 - 18
	// attacksTitleH — отступ и заголовок блока «Приступы».
	attacksTitleH = 11.0
	// footnoteH — дисклеймер под таблицей.
	footnoteH = 14.0
)

func (a Attack) cells() []string {
	return []string{a.Date, a.Start, a.Duration, strconv.Itoa(a.Intensity), a.Zones, a.Character, a.Triggers, a.Meds}
}

func rowHeight(pdf *fpdf.Fpdf, cells []string) float64 {
	h := minRowH
	for i, c := range cells {
		h = max(h, float64(len(pdf.SplitText(c, cols[i].w-2)))*cellLineH)
	}

	return h
}

// attacks выводит список приступов. Если он не помещается под итогами целиком, начинаем с новой
// страницы: первая остаётся сводкой.
func attacks(pdf *fpdf.Fpdf, list []Attack) {
	pdf.SetFont(font, "", 8)

	heights := make([]float64, len(list))
	total := attacksTitleH + headH + footnoteH

	for i, a := range list {
		heights[i] = rowHeight(pdf, a.cells())
		total += heights[i]
	}

	if pdf.GetY()+total > pageBottom {
		pdf.AddPage()
	}

	section(pdf, "Приступы")

	if len(list) == 0 {
		text(pdf, "За период записей нет.")
		return
	}

	header := func() {
		pdf.SetFont(font, "B", 8)
		pdf.SetFillColor(238, 236, 246)

		for _, c := range cols {
			pdf.CellFormat(c.w, headH, c.title, "1", 0, "L", true, 0, "")
		}

		pdf.Ln(-1)
		pdf.SetFont(font, "", 8)
	}
	header()

	for n, a := range list {
		h := heights[n]

		if pdf.GetY()+h > pageBottom {
			pdf.AddPage()
			header()
		}

		x, y := pdf.GetX(), pdf.GetY()
		for i, c := range a.cells() {
			pdf.Rect(x, y, cols[i].w, h, "D")
			pdf.SetXY(x+1, y+0.5)
			pdf.MultiCell(cols[i].w-2, cellLineH, c, "", "L", false)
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

// isoDate — «24 декабря 2026» из даты YYYY-MM-DD.
func isoDate(s string) string {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return s
	}

	return ruDate(t)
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
