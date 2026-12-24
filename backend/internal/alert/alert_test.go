package alert

import (
	"context"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestAdmit(t *testing.T) {
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	n := New(func() time.Time { return now })

	if text, ok := n.admit("create reading"); !ok || !strings.Contains(text, "create reading") {
		t.Fatalf("first: %q, %v", text, ok)
	}

	for range 3 {
		now = now.Add(time.Minute)

		if _, ok := n.admit("create reading"); ok {
			t.Fatal("repeat within an hour was sent")
		}
	}

	if _, ok := n.admit("other"); !ok {
		t.Fatal("another failure was suppressed")
	}

	now = now.Add(time.Hour)

	if text, ok := n.admit("create reading"); !ok || !strings.HasSuffix(text, ": 3") {
		t.Fatalf("after an hour: %q, %v", text, ok)
	}
}

func TestAdmitHourLimit(t *testing.T) {
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	n := New(func() time.Time { return now })
	sent := 0

	for i := range 3 * maxKeys {
		if _, ok := n.admit("failure " + strconv.Itoa(i)); ok {
			sent++
		}
	}

	if sent != maxPerHour {
		t.Fatalf("sent %d, want %d", sent, maxPerHour)
	}

	if len(n.seen) > maxKeys {
		t.Fatalf("remembered %d failures", len(n.seen))
	}
}

func TestHandler(t *testing.T) {
	n := New(time.Now)
	log := slog.New(n.Handler(slog.NewTextHandler(io.Discard, nil))).With("a", 1)

	log.Info("ok")
	log.Warn("not sent")
	log.Error("get user", "err", "note: болит слева")

	got := make(chan string, 2)
	ctx, cancel := context.WithCancel(t.Context())

	go n.Run(ctx, func(_ context.Context, text string) error {
		got <- text

		cancel()

		return nil
	}, log)

	if text := <-got; text != "⚠️ Сбой: get user" {
		t.Fatalf("text %q", text)
	}
}
