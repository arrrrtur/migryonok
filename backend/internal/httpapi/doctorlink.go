package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/doctorlink"
	"github.com/arrrrtur/migryonok/backend/internal/report"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

type linkJSON struct {
	// URL — полный адрес, если известен адрес сервиса (WEBAPP_URL), иначе путь /d/<токен>.
	// Пустой — ключ сервера сменился: ссылка работает, но показать её снова нельзя.
	URL       string    `json:"url"`
	Period    string    `json:"period"`
	ExpiresAt time.Time `json:"expires_at"`
}

type linkStateJSON struct {
	Link *linkJSON `json:"link"`
}

func (s *Server) linkKeys() doctorlink.Keys { return doctorlink.NewKeys(s.BotToken, s.LinkSecret) }

func (s *Server) linkJSON(l db.DoctorLink) *linkJSON {
	out := &linkJSON{Period: l.Period, ExpiresAt: l.ExpiresAt}
	if token, ok := s.linkKeys().Token(l.KeyVersion, l.TokenSalt, l.TokenHash); ok {
		out.URL = strings.TrimRight(s.PublicURL, "/") + doctorlink.Path(token)
	}

	return out
}

func (s *Server) getDoctorLink(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	l, err := db.New(s.Pool).GetActiveDoctorLink(ctx, db.GetActiveDoctorLinkParams{UserID: userID(ctx), Now: s.Now()})
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusOK, linkStateJSON{})
		return
	}

	if err != nil {
		s.fail(w, r, "doctor link", err)
		return
	}

	writeJSON(w, http.StatusOK, linkStateJSON{Link: s.linkJSON(l)})
}

// postDoctorLink создаёт новую ссылку на 7 дней и в той же транзакции отзывает прежние.
func (s *Server) postDoctorLink(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := userID(ctx)
	now := s.Now().UTC()

	var in struct {
		Period string `json:"period"`
	}
	// Приложения, открытые до обновления, присылают пустое тело.
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(&in); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "bad json")
		return
	}

	if in.Period == "" {
		in.Period = doctorlink.DefaultPeriod
	}

	if _, _, err := diary.PeriodWindow(now, in.Period); err != nil {
		writeError(w, http.StatusUnprocessableEntity, badPeriod)
		return
	}

	keys := s.linkKeys()

	salt, _, hash, err := keys.New()
	if err != nil {
		s.fail(w, r, "doctor link token", err)
		return
	}

	var l db.DoctorLink

	err = s.inTx(ctx, func(q *db.Queries) error {
		if err := q.RevokeDoctorLinks(ctx, db.RevokeDoctorLinksParams{UserID: uid, Now: now}); err != nil {
			return err
		}

		var err error

		l, err = q.CreateDoctorLink(ctx, db.CreateDoctorLinkParams{
			UserID: uid, TokenSalt: salt, TokenHash: hash, KeyVersion: keys.Current, Period: in.Period,
			CreatedAt: now, ExpiresAt: now.Add(doctorlink.TTL),
		})

		return err
	})
	if err != nil {
		s.fail(w, r, "create doctor link", err)
		return
	}

	writeJSON(w, http.StatusCreated, linkStateJSON{Link: s.linkJSON(l)})
}

func (s *Server) deleteDoctorLink(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	err := db.New(s.Pool).RevokeDoctorLinks(ctx, db.RevokeDoctorLinksParams{UserID: userID(ctx), Now: s.Now().UTC()})
	if err != nil {
		s.fail(w, r, "revoke doctor link", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// publicHeaders — страница врача не кэшируется, не индексируется и не уходит в Referer.
func publicHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Robots-Tag", "noindex, nofollow")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

// linkUser находит пользователя по токену из пути. Отозванная, просроченная, несуществующая
// ссылка и мусор в пути дают одинаковый ответ 404.
func (s *Server) linkUser(w http.ResponseWriter, r *http.Request) (db.User, db.DoctorLink, bool) {
	ctx := r.Context()
	token := chi.URLParam(r, "token")

	if !doctorlink.ValidFormat(token) {
		s.linkNotFound(w)
		return db.User{}, db.DoctorLink{}, false
	}

	q := db.New(s.Pool)

	l, err := q.GetDoctorLinkByHash(ctx, db.GetDoctorLinkByHashParams{TokenHash: doctorlink.Hash(token), Now: s.Now()})
	if errors.Is(err, pgx.ErrNoRows) {
		s.linkNotFound(w)
		return db.User{}, db.DoctorLink{}, false
	}

	if err != nil {
		s.fail(w, r, "doctor link lookup", err)
		return db.User{}, db.DoctorLink{}, false
	}

	u, err := q.GetUser(ctx, l.UserID)
	if err != nil {
		s.fail(w, r, "doctor link user", err)
		return db.User{}, db.DoctorLink{}, false
	}

	return u, l, true
}

func (s *Server) linkNotFound(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write(report.InvalidHTML())
}

// doctorPage — отчёт для врача в браузере без входа.
func (s *Server) doctorPage(w http.ResponseWriter, r *http.Request) {
	u, l, ok := s.linkUser(w, r)
	if !ok {
		return
	}

	data, err := s.reportData(r.Context(), u, l.Period)
	if err != nil {
		s.fail(w, r, "doctor page data", err)
		return
	}

	page, err := report.HTML(report.Page{
		Data: data, PDFHref: chi.URLParam(r, "token") + "/pdf", ExpiresAt: l.ExpiresAt.In(loadLocation(u.Tz)),
	})
	if err != nil {
		s.fail(w, r, "doctor page", err)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(page)
}

// doctorPDF — тот же отчёт файлом.
func (s *Server) doctorPDF(w http.ResponseWriter, r *http.Request) {
	u, l, ok := s.linkUser(w, r)
	if !ok {
		return
	}

	pdf, err := s.buildReport(r.Context(), u, l.Period)
	if err != nil {
		s.fail(w, r, "doctor pdf", err)
		return
	}

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="migryonok-report.pdf"`)
	_, _ = w.Write(pdf) //nolint:gosec // G705: это PDF с Content-Type application/pdf и CSP default-src 'none', не HTML
}
