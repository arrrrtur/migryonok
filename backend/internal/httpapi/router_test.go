package httpapi

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHealthz(t *testing.T) {
	c := newAPI(t, 9_700_003, time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC))
	check := func(want int) {
		t.Helper()

		rec := httptest.NewRecorder()
		c.h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", http.NoBody))

		if rec.Code != want {
			t.Fatalf("code %d, want %d", rec.Code, want)
		}
	}

	check(http.StatusNoContent)

	pool := testPool(t)
	pool.Close()

	s := &Server{Pool: pool, Log: slog.New(slog.DiscardHandler)}
	c.h = s.Router()

	check(http.StatusServiceUnavailable)
}

func TestRecoverer(t *testing.T) {
	var journal bytes.Buffer

	s := &Server{Log: slog.New(slog.NewTextHandler(&journal, nil))}
	h := s.recoverer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", http.NoBody))

	if rec.Code != http.StatusInternalServerError || !strings.Contains(journal.String(), "level=ERROR") {
		t.Fatalf("code %d, journal %q", rec.Code, journal.String())
	}
}
