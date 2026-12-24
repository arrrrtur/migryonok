package report

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strings"
)

// File — файл для отправки в чат.
type File struct {
	Name string
	Data []byte
}

// utf8BOM — без него Excel открывает русский текст в неверной кодировке.
const utf8BOM = "\xef\xbb\xbf"

// CSV — таблица для Excel: BOM и разделитель «;», как ждёт русская версия.
func CSV(header []string, rows [][]string) ([]byte, error) {
	var buf bytes.Buffer

	buf.WriteString(utf8BOM)

	w := csv.NewWriter(&buf)
	w.Comma = ';'
	w.UseCRLF = true

	if err := w.Write(header); err != nil {
		return nil, fmt.Errorf("csv: %w", err)
	}

	for _, row := range rows {
		safe := make([]string, len(row))
		for i, c := range row {
			safe[i] = plainCell(c)
		}

		if err := w.Write(safe); err != nil {
			return nil, fmt.Errorf("csv: %w", err)
		}
	}

	w.Flush()

	if err := w.Error(); err != nil {
		return nil, fmt.Errorf("csv: %w", err)
	}

	return buf.Bytes(), nil
}

// plainCell не даёт Excel принять текст пользователя за формулу.
func plainCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}

	return s
}

// Num — число с десятичной запятой.
func Num(v float64) string { return num(v) }
