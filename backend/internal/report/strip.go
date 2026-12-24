package report

import (
	"fmt"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
)

// painColors — шкала боли 0–10, та же, что в приложении (webapp/src/design/tokens.ts).
var painColors = [...][3]int{
	{0xf1, 0xeb, 0xe6}, {0xfd, 0xdb, 0xb8}, {0xfc, 0xcd, 0xa1}, {0xfa, 0xbf, 0x8a}, {0xf9, 0xb1, 0x73}, {0xf7, 0xa3, 0x5c},
	{0xe1, 0x8c, 0x4e}, {0xcb, 0x75, 0x40}, {0xb6, 0x5e, 0x31}, {0xa0, 0x47, 0x23}, {0x8a, 0x30, 0x15},
}

const (
	// painDarkFrom — с этой силы фон тёмный, и цифра на нём белая.
	painDarkFrom = 8
	// painUnrated — цвет дня с болью, сила которой не записана.
	painUnrated = 5
)

// painCSS — классы p0…p10 страницы врача.
func painCSS() string {
	var b strings.Builder

	for i, c := range painColors {
		ink := "#1d1838"
		if i >= painDarkFrom {
			ink = "#fff"
		}

		fmt.Fprintf(&b, ".sr .p%d{background:#%02x%02x%02x;color:%s}", i, c[0], c[1], c[2], ink)
	}

	return b.String()
}

type stripCell struct {
	Class string
	Text  string
	Title string
	// pain — цвет по шкале; −1 — день без боли или без записи.
	pain int
}

type stripRow struct {
	Label string
	// Cells — 31 клетка; дни вне периода пустые.
	Cells  []stripCell
	Totals string
}

const monthCells = 31

// stripRows — полоса дней: строка на месяц.
func stripRows(r diary.Report) []stripRow {
	rows := make([]stripRow, 0, len(r.Months))
	at := map[string]int{}

	for i, m := range r.Months {
		month, _ := time.Parse("2006-01", m.Month)
		at[m.Month] = i

		cells := make([]stripCell, monthCells)
		for k := range cells {
			cells[k].pain = -1
		}

		rows = append(rows, stripRow{
			Label: monthsNom[month.Month()-1], Cells: cells,
			Totals: fmt.Sprintf("боль %d, лекарства %d", m.PainDays, m.MedDays),
		})
	}

	for _, d := range r.Calendar {
		day, err := time.Parse(time.DateOnly, d.Date)
		if err != nil {
			continue
		}

		rows[at[day.Format("2006-01")]].Cells[day.Day()-1] = cellOf(d, ruDate(day))
	}

	return rows
}

func cellOf(d diary.ReportDay, date string) stripCell {
	switch {
	case d.State == diary.DayFree:
		return stripCell{Class: "free", Title: date + ": без боли", pain: -1}
	case d.State != diary.DayPainful:
		return stripCell{Class: "no", Title: date + ": нет записи", pain: -1}
	case d.Intensity == nil:
		return stripCell{Class: "p" + itoa(painUnrated), Text: "•", Title: date + ": болела, сила не записана", pain: painUnrated}
	default:
		v := *d.Intensity
		return stripCell{Class: "p" + itoa(v), Text: itoa(v), Title: fmt.Sprintf("%s: боль %d", date, v), pain: v}
	}
}

// numbers — главные числа в ряд.
func numbers(pdf *fpdf.Fpdf, list []Number) {
	w := contentW / float64(len(list))
	y := pdf.GetY()

	for i, n := range list {
		x := margin + float64(i)*w

		pdf.SetXY(x, y)
		pdf.SetFont(font, "B", 20)
		pdf.SetTextColor(20, 20, 20)
		pdf.CellFormat(w-2, 9, n.Value, "", 2, "L", false, 0, "")
		pdf.SetFont(font, "", 9)
		pdf.SetTextColor(60, 60, 60)
		pdf.CellFormat(w-2, 4.5, n.Label, "", 2, "L", false, 0, "")

		if n.Note != "" {
			pdf.SetFont(font, "", 8)
			pdf.SetTextColor(110, 110, 110)
			pdf.CellFormat(w-2, 4, n.Note, "", 2, "L", false, 0, "")
		}
	}

	pdf.SetXY(margin, y+18)
}

// Размеры полосы дней, мм.
const (
	stripLabelW = 21.0
	stripCellW  = 3.95
	stripRowH   = 4.6
)

// strip — полоса дней по месяцам. Сила в клетке цифрой: отчёт печатают и на чёрно-белом принтере.
func strip(pdf *fpdf.Fpdf, r diary.Report) {
	section(pdf, "Дни по месяцам")
	pdf.SetLineWidth(0.1)
	pdf.SetDrawColor(150, 150, 150)

	for _, row := range stripRows(r) {
		y := pdf.GetY()

		pdf.SetXY(margin, y)
		pdf.SetFont(font, "", 8)
		pdf.SetTextColor(40, 40, 40)
		pdf.CellFormat(stripLabelW, stripRowH, row.Label, "", 0, "L", false, 0, "")

		for i, c := range row.Cells {
			drawCell(pdf, c, margin+stripLabelW+float64(i)*stripCellW, y)
		}

		pdf.SetXY(margin+stripLabelW+monthCells*stripCellW+2, y)
		pdf.SetFont(font, "", 8)
		pdf.SetTextColor(40, 40, 40)
		pdf.CellFormat(0, stripRowH, row.Totals, "", 0, "L", false, 0, "")
		pdf.SetXY(margin, y+stripRowH)
	}

	pdf.Ln(1)
	pdf.SetFont(font, "", 8)
	pdf.SetTextColor(110, 110, 110)
	pdf.MultiCell(contentW, 4, "Цифра: сила боли, темнее значит сильнее. Зелёный: без боли. Перечёркнутая клетка: нет записи.", "", "L", false)
	pdf.SetLineWidth(0.2)
	pdf.SetDrawColor(0, 0, 0)
}

func drawCell(pdf *fpdf.Fpdf, c stripCell, x, y float64) {
	const w, h = stripCellW - 0.35, stripRowH - 0.6

	switch {
	case c.pain >= 0:
		rgb := painColors[c.pain]
		pdf.SetFillColor(rgb[0], rgb[1], rgb[2])
		pdf.Rect(x, y, w, h, "F")

		if c.pain >= painDarkFrom {
			pdf.SetTextColor(255, 255, 255)
		} else {
			pdf.SetTextColor(29, 24, 56)
		}

		pdf.SetFont(font, "B", 6.5)
		pdf.SetXY(x-0.5, y)
		pdf.CellFormat(w+1, h, c.Text, "", 0, "C", false, 0, "")
	case c.Class == "free":
		pdf.SetFillColor(181, 220, 159)
		pdf.Rect(x, y, w, h, "F")
	case c.Class == "no":
		pdf.Rect(x, y, w, h, "D")
		pdf.Line(x, y+h, x+w, y)
	}
}

// Ширина столбцов таблицы лекарств, мм.
var medCols = [...]float64{72, 18, 20, 22, 24, 26}

func medsTable(pdf *fpdf.Fpdf, rows [][]string) {
	pdf.SetFont(font, "B", 8)
	pdf.SetFillColor(238, 236, 246)
	pdf.SetTextColor(40, 40, 40)

	for i, c := range MedHead {
		pdf.CellFormat(medCols[i], headH, c, "1", 0, "L", true, 0, "")
	}

	pdf.Ln(-1)
	pdf.SetFont(font, "", 8)

	for _, row := range rows {
		for i, c := range row {
			if i == 0 {
				c = pdf.SplitText(c, medCols[0]-2)[0]
			}

			pdf.CellFormat(medCols[i], minRowH, c, "1", 0, "L", false, 0, "")
		}

		pdf.Ln(-1)
	}
}
