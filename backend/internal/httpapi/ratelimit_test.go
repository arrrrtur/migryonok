package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	l := newLimiter(2, 5)

	for i := range 5 {
		if _, ok := l.allow("a", now); !ok {
			t.Fatalf("request %d of the burst rejected", i)
		}
	}

	if retry, ok := l.allow("a", now); ok || retry <= 0 {
		t.Fatalf("over the burst: retry %v, ok %v", retry, ok)
	}

	if _, ok := l.allow("b", now); !ok {
		t.Fatal("another user is limited too")
	}

	if _, ok := l.allow("a", now.Add(time.Second)); !ok {
		t.Fatal("not refilled in a second")
	}

	l.allow("c", now.Add(limiterIdle+2*time.Second))

	if len(l.users) != 1 {
		t.Fatalf("kept %d counters, want 1", len(l.users))
	}
}

func TestLimiterMemory(t *testing.T) {
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	l := newLimiter(1, 1)

	for i := range limiterMax + 10 {
		l.allow(strconv.Itoa(i), now)
	}

	if len(l.users) > limiterMax {
		t.Fatalf("kept %d counters", len(l.users))
	}
}

func TestByAddr(t *testing.T) {
	for _, tt := range []struct{ forwarded, want string }{
		{"", "192.0.2.1"},
		{"203.0.113.7", "203.0.113.7"},
		{"1.1.1.1, 203.0.113.7", "203.0.113.7"},
	} {
		r := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		if tt.forwarded != "" {
			r.Header.Set("X-Forwarded-For", tt.forwarded)
		}

		if got := byAddr(r); got != tt.want {
			t.Errorf("X-Forwarded-For %q: %q, want %q", tt.forwarded, got, tt.want)
		}
	}
}

func TestUserLimit(t *testing.T) {
	c := newAPI(t, 9_700_001, time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC))
	c.onboard() // два запроса

	for range userBurst - 2 {
		c.do(http.MethodGet, "/me", nil, http.StatusOK, nil)
	}

	c.do(http.MethodGet, "/me", nil, http.StatusTooManyRequests, nil)

	other := *c
	other.userID = 9_700_002

	t.Cleanup(func() { _, _ = c.pool.Exec(t.Context(), "DELETE FROM users WHERE id = $1", other.userID) })
	other.do(http.MethodGet, "/me", nil, http.StatusOK, nil)
}
