package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

type triggerJSON struct {
	ID    int64   `json:"id"`
	Title string  `json:"title"`
	Code  *string `json:"code"`
}

// FrequencyWindow — за какой срок считаем частоту триггеров для сортировки чипов.
const frequencyDays = 90

const maxTriggerTitle = 40

func (s *Server) listTriggers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	rows, err := db.New(s.Pool).ListTriggers(ctx, db.ListTriggersParams{
		UserID: userID(ctx), Since: s.Now().AddDate(0, 0, -frequencyDays),
	})
	if err != nil {
		s.fail(w, r, "list triggers", err)
		return
	}

	out := make([]triggerJSON, 0, len(rows))
	for _, t := range rows {
		out = append(out, triggerJSON{ID: t.ID, Title: t.Title, Code: t.Code})
	}

	writeJSON(w, http.StatusOK, out)
}

// postTrigger добавляет свой триггер; дубликат без учёта регистра возвращает существующий.
func (s *Server) postTrigger(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title string `json:"title"`
	}
	if !decode(w, r, &in) {
		return
	}

	title := strings.TrimSpace(in.Title)
	if title == "" || utf8.RuneCountInString(title) > maxTriggerTitle {
		writeError(w, http.StatusUnprocessableEntity, "bad title")
		return
	}

	ctx := r.Context()
	uid := userID(ctx)

	var t db.Trigger

	err := s.inTx(ctx, func(q *db.Queries) error {
		var err error

		t, err = q.FindUserTrigger(ctx, db.FindUserTriggerParams{UserID: &uid, Title: title})
		if err == nil {
			return q.UnarchiveTrigger(ctx, db.UnarchiveTriggerParams{ID: t.ID, UserID: &uid})
		}

		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		t, err = q.CreateUserTrigger(ctx, db.CreateUserTriggerParams{UserID: &uid, Title: title})

		return err
	})
	if err != nil {
		s.fail(w, r, "create trigger", err)
		return
	}

	writeJSON(w, http.StatusOK, triggerJSON{ID: t.ID, Title: t.Title, Code: t.Code})
}
