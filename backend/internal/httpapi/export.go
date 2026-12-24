package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/report"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// postExport присылает в чат всё, что хранится о пользователе: таблицы за всё время и файл JSON.
func (s *Server) postExport(w http.ResponseWriter, r *http.Request) {
	s.sendFiles(w, r, &s.exportLimit,
		"Все данные дневника: таблицы за всё время и полный файл JSON. Здесь записи о здоровье и ваши заметки, пересылайте осторожно.",
		s.exportFiles)
}

func (s *Server) exportFiles(ctx context.Context, u db.User) ([]report.File, error) {
	q := db.New(s.Pool)
	in := diary.StatsInput{Today: diary.LocalDate(s.Now(), loadLocation(u.Tz))}

	first, err := q.FirstEntryDate(ctx, db.FirstEntryDateParams{UserID: u.ID, Today: in.Today})
	if err != nil {
		return nil, err
	}

	if err := loadStats(ctx, q, u, first, &in); err != nil {
		return nil, err
	}

	in.First = first

	files, err := s.tables(ctx, q, u, diary.ComputeWhole(in))
	if err != nil {
		return nil, err
	}

	raw, err := q.ExportUser(ctx, u.ID)
	if err != nil {
		return nil, err
	}

	var full bytes.Buffer
	if err := json.Indent(&full, raw, "", "  "); err != nil {
		return nil, err
	}

	return append(files, report.File{Name: "migryonok-vse-dannye-" + s.localToday(u) + ".json", Data: full.Bytes()}), nil
}
