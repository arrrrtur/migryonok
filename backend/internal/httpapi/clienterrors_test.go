package httpapi

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientError(t *testing.T) {
	var (
		journal bytes.Buffer
		alerts  []string
	)

	// Без времени записи: в его цифрах случайно находятся «утёкшие» числа.
	noTime := &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		if a.Key == slog.TimeKey {
			return slog.Attr{}
		}

		return a
	}}
	s := &Server{Log: slog.New(slog.NewTextHandler(&journal, noTime)), Alert: func(text string) { alerts = append(alerts, text) }}
	body := `{"name":"TypeError","message":"bad \"болит слева\" суматриптан 50 at x","screen":"/record/1234","version":"v0.8.0",
		"stack":["index-Ab1.js:10:25","note: болит","Head3D.js:1:2"]}`
	rec := httptest.NewRecorder()
	s.postClientError(rec, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))

	if rec.Code != http.StatusNoContent {
		t.Fatalf("code %d: %s", rec.Code, rec.Body)
	}

	got := journal.String() + strings.Join(alerts, "")
	for _, leak := range []string{"болит", "суматриптан", "50", "1234", "note"} {
		if strings.Contains(got, leak) {
			t.Errorf("%q leaked: %s", leak, got)
		}
	}

	for _, want := range []string{"TypeError", "/record/N", "v0.8.0", "index-Ab1.js:10:25 Head3D.js:1:2"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %s", want, got)
		}
	}
}
