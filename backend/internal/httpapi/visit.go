package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/arrrrtur/migryonok/backend/internal/reminders"
	"github.com/arrrrtur/migryonok/backend/internal/report"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

const (
	kindVisitPrep = "visit_prep"

	maxQuestions   = 30
	maxQuestionLen = 300
)

type visitAtJSON struct {
	VisitAt time.Time `json:"visit_at"`
	Tz      string    `json:"tz"`
}

type questionJSON struct {
	ID   int64  `json:"id"`
	Text string `json:"text"`
	Done bool   `json:"done"`
}

type visitJSON struct {
	// Visit — ближайший приём; nil — дата не указана.
	Visit *visitAtJSON `json:"visit"`
	// ReminderAt — когда бот напомнит собрать отчёт (UTC); nil — напоминания нет.
	ReminderAt *time.Time     `json:"reminder_at"`
	Questions  []questionJSON `json:"questions"`
}

func (s *Server) visitState(ctx context.Context, q *db.Queries, userID int64) (visitJSON, error) {
	out := visitJSON{Questions: []questionJSON{}}

	v, err := q.GetDoctorVisit(ctx, userID)

	switch {
	case err == nil:
		out.Visit = &visitAtJSON{VisitAt: v.VisitAt, Tz: v.Tz}
	case !errors.Is(err, pgx.ErrNoRows):
		return out, err
	}

	rem, err := q.GetEnabledUserReminder(ctx, db.GetEnabledUserReminderParams{UserID: userID, Kind: kindVisitPrep})

	switch {
	case err == nil:
		out.ReminderAt = &rem.NextFireAt
	case !errors.Is(err, pgx.ErrNoRows):
		return out, err
	}

	list, err := q.ListVisitQuestions(ctx, userID)
	if err != nil {
		return out, err
	}

	for _, x := range list {
		out.Questions = append(out.Questions, questionJSON{ID: x.ID, Text: x.Text, Done: x.Done})
	}

	return out, nil
}

func (s *Server) getVisit(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	out, err := s.visitState(ctx, db.New(s.Pool), userID(ctx))
	if err != nil {
		s.fail(w, r, "visit", err)
		return
	}

	writeJSON(w, http.StatusOK, out)
}

// putVisit сохраняет дату приёма и в той же транзакции пересоздаёт напоминание за 3 дня.
func (s *Server) putVisit(w http.ResponseWriter, r *http.Request) {
	var in struct {
		VisitAt time.Time `json:"visit_at"`
	}
	if !decode(w, r, &in) {
		return
	}

	ctx := r.Context()
	now := s.Now().UTC()

	if !in.VisitAt.After(now) {
		writeError(w, http.StatusUnprocessableEntity, "visit_at must be in the future")
		return
	}

	var out visitJSON

	err := s.inTx(ctx, func(q *db.Queries) error {
		u, err := q.GetUser(ctx, userID(ctx))
		if err != nil {
			return err
		}

		if _, err := q.UpsertDoctorVisit(ctx, db.UpsertDoctorVisitParams{UserID: u.ID, VisitAt: in.VisitAt.UTC(), Tz: u.Tz}); err != nil {
			return err
		}

		if err := q.DisableUserRemindersOfKind(ctx, db.DisableUserRemindersOfKindParams{UserID: u.ID, Kind: kindVisitPrep}); err != nil {
			return err
		}

		at, ok, err := reminders.VisitPrepAt(in.VisitAt, loadLocation(u.Tz), now)
		if err != nil {
			return err
		}

		if ok {
			_, err = q.CreateOneShotReminder(ctx, db.CreateOneShotReminderParams{UserID: u.ID, Kind: kindVisitPrep, Tz: u.Tz, NextFireAt: at})
			if err != nil {
				return err
			}
		}

		out, err = s.visitState(ctx, q, u.ID)

		return err
	})
	if err != nil {
		s.fail(w, r, "put visit", err)
		return
	}

	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteVisit(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := userID(ctx)

	var out visitJSON

	err := s.inTx(ctx, func(q *db.Queries) error {
		if err := q.DeleteDoctorVisit(ctx, uid); err != nil {
			return err
		}

		if err := q.DisableUserRemindersOfKind(ctx, db.DisableUserRemindersOfKindParams{UserID: uid, Kind: kindVisitPrep}); err != nil {
			return err
		}

		var err error

		out, err = s.visitState(ctx, q, uid)

		return err
	})
	if err != nil {
		s.fail(w, r, "delete visit", err)
		return
	}

	writeJSON(w, http.StatusOK, out)
}

// questionText обрезает пробелы и проверяет длину вопроса.
func questionText(s string) (string, bool) {
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)

	return s, n > 0 && n <= maxQuestionLen
}

func (s *Server) postQuestion(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text string `json:"text"`
	}
	if !decode(w, r, &in) {
		return
	}

	text, ok := questionText(in.Text)
	if !ok {
		writeError(w, http.StatusUnprocessableEntity, "text must be 1..300 characters")
		return
	}

	ctx := r.Context()

	x, err := db.New(s.Pool).CreateVisitQuestion(ctx, db.CreateVisitQuestionParams{UserID: userID(ctx), Text: text, MaxCount: maxQuestions})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusUnprocessableEntity, "too many questions")
		return
	}

	if err != nil {
		s.fail(w, r, "create question", err)
		return
	}

	writeJSON(w, http.StatusCreated, questionJSON{ID: x.ID, Text: x.Text, Done: x.Done})
}

func (s *Server) patchQuestion(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}

	var in struct {
		Done bool `json:"done"`
	}
	if !decode(w, r, &in) {
		return
	}

	ctx := r.Context()

	x, err := db.New(s.Pool).SetVisitQuestionDone(ctx, db.SetVisitQuestionDoneParams{ID: id, UserID: userID(ctx), Done: in.Done})
	if err != nil {
		s.fail(w, r, "update question", err)
		return
	}

	writeJSON(w, http.StatusOK, questionJSON{ID: x.ID, Text: x.Text, Done: x.Done})
}

func (s *Server) deleteQuestion(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}

	ctx := r.Context()

	n, err := db.New(s.Pool).DeleteVisitQuestion(ctx, db.DeleteVisitQuestionParams{ID: id, UserID: userID(ctx)})
	if err == nil && n == 0 {
		err = pgx.ErrNoRows
	}

	if err != nil {
		s.fail(w, r, "delete question", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// deleteDoneQuestions — «Убрать отмеченные» после приёма.
func (s *Server) deleteDoneQuestions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	if err := db.New(s.Pool).DeleteDoneVisitQuestions(ctx, userID(ctx)); err != nil {
		s.fail(w, r, "delete done questions", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// reportPrep — блок «К приёму» для отчёта: два последних MIDAS, будущий приём, открытые вопросы.
func (s *Server) reportPrep(ctx context.Context, q *db.Queries, userID int64) (report.Prep, error) {
	var p report.Prep

	midas, err := q.ListMidasResults(ctx, db.ListMidasResultsParams{UserID: userID, MaxRows: 2})
	if err != nil {
		return p, err
	}

	if len(midas) > 0 {
		p.Midas = &report.MidasScore{Score: int(midas[0].Score), Date: midas[0].LocalDate}
	}

	if len(midas) > 1 {
		p.MidasPrev = &report.MidasScore{Score: int(midas[1].Score), Date: midas[1].LocalDate}
	}

	v, err := q.GetDoctorVisit(ctx, userID)

	switch {
	case err == nil && v.VisitAt.After(s.Now()):
		at := v.VisitAt.In(loadLocation(v.Tz))
		p.VisitAt = &at
	case err != nil && !errors.Is(err, pgx.ErrNoRows):
		return p, err
	}

	open, err := q.ListOpenVisitQuestions(ctx, userID)
	if err != nil {
		return p, err
	}

	for _, x := range open {
		p.Questions = append(p.Questions, x.Text)
	}

	return p, nil
}
