package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// maxBody — запросы Mini App маленькие: запись приступа укладывается в пару килобайт.
const maxBody = 64 << 10

// errBadRequest — тело или параметры не прошли проверку (ответ 400/422 уже отправлен).
var errBadRequest = errors.New("bad request")

// decode читает JSON-тело и отвечает 400 при ошибке.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBody))
	dec.DisallowUnknownFields()

	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "bad json")
		return false
	}

	return true
}

// userID — Telegram user id из проверенной initData (никогда из тела запроса).
func userID(ctx context.Context) int64 { return InitData(ctx).User.ID }

// user загружает пользователя; нужен для его таймзоны.
func (s *Server) user(ctx context.Context) (db.User, error) {
	return db.New(s.Pool).GetUser(ctx, userID(ctx))
}

// loadLocation возвращает зону пользователя; некорректное имя в БД трактуем как UTC.
func loadLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}

	return loc
}

// localDay — полночь локальной даты момента t в зоне loc, записанная как дата без зоны.
func localDay(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// idParam разбирает {id} из пути; 404 при мусоре.
func idParam(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, "not found")
		return 0, false
	}

	return id, true
}

// fail пишет ответ по ошибке хранилища: 404 для pgx.ErrNoRows, иначе 500 с логом.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, op string, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not found")
		return
	}

	if errors.Is(err, errBadRequest) {
		return
	}

	// Клиент закрыл соединение, не дождавшись ответа: это не сбой сервера.
	if errors.Is(r.Context().Err(), context.Canceled) {
		s.Log.InfoContext(r.Context(), "request canceled", "op", op)
		return
	}

	s.Log.ErrorContext(r.Context(), op, "err", err)
	writeError(w, http.StatusInternalServerError, "internal error")
}

// inTx выполняет fn в транзакции.
func (s *Server) inTx(ctx context.Context, fn func(q *db.Queries) error) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // после Commit вернёт ErrTxClosed, это нормально

	if err := fn(db.New(tx)); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// decodeWithKeys читает тело и возвращает ещё и набор пришедших полей: так видно,
// какие поля пришли явным null.
func decodeWithKeys(w http.ResponseWriter, r *http.Request, v any) (map[string]json.RawMessage, bool) {
	var raw map[string]json.RawMessage

	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody))
	if err != nil || json.Unmarshal(body, &raw) != nil || json.Unmarshal(body, v) != nil {
		writeError(w, http.StatusBadRequest, "bad json")
		return nil, false
	}

	return raw, true
}

// numericPtr — значение numeric из БД как *float64 (nil для NULL).
func numericPtr(n pgtype.Numeric) *float64 {
	f, err := n.Float64Value()
	if err != nil || !f.Valid {
		return nil
	}

	return &f.Float64
}
