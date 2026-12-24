// Package alert сообщает владельцу сервиса о сбоях в Telegram. В сообщение попадает только название
// сбоя из кода: текст ошибки может содержать данные пользователя и остаётся в журнале сервера.
package alert

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

const (
	// repeatAfter — об одном и том же сбое сообщаем не чаще.
	repeatAfter = time.Hour
	// maxPerHour — общий предел: при большой аварии сбоев много, а сообщить достаточно несколько раз.
	maxPerHour = 10
	// maxKeys — сколько разных сбоев помнить.
	maxKeys = 200
	// queueSize — сообщения, которые ждут отправки; лишние отбрасываются, журнал их сохранит.
	queueSize   = 16
	sendTimeout = 10 * time.Second
)

// Sender отправляет сообщение владельцу (реализует бот).
type Sender func(ctx context.Context, text string) error

// Notifier собирает сбои и отправляет о них сообщения. Нулевое значение не годится, см. New.
type Notifier struct {
	now   func() time.Time
	queue chan string

	mu     sync.Mutex
	seen   map[string]*state
	window time.Time
	sent   int
}

type state struct {
	last    time.Time
	skipped int
}

func New(now func() time.Time) *Notifier {
	return &Notifier{now: now, queue: make(chan string, queueSize), seen: map[string]*state{}}
}

// Report сообщает о сбое what. Не блокирует и ничего не ждёт.
func (n *Notifier) Report(what string) {
	text, ok := n.admit(what)
	if !ok {
		return
	}

	select {
	case n.queue <- text:
	default:
	}
}

// admit решает, сообщать ли о сбое, и составляет текст.
func (n *Notifier) admit(what string) (string, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()

	now := n.now()
	if now.Sub(n.window) >= time.Hour {
		n.window, n.sent = now, 0
	}

	s := n.seen[what]
	if s == nil {
		if len(n.seen) >= maxKeys {
			clear(n.seen)
		}

		s = &state{}
		n.seen[what] = s
	}

	if !s.last.IsZero() && now.Sub(s.last) < repeatAfter || n.sent >= maxPerHour {
		s.skipped++
		return "", false
	}

	text := "⚠️ Сбой: " + what
	if s.skipped > 0 {
		text += fmt.Sprintf("\nПовторов с прошлого сообщения: %d", s.skipped)
	}

	s.last, s.skipped = now, 0
	n.sent++

	return text, true
}

// Run отправляет накопленные сообщения до отмены ctx.
func (n *Notifier) Run(ctx context.Context, send Sender, log *slog.Logger) {
	for {
		select {
		case <-ctx.Done():
			return
		case text := <-n.queue:
			sendCtx, cancel := context.WithTimeout(ctx, sendTimeout)
			err := send(sendCtx, text)

			cancel()

			if err != nil {
				// Warn, а не Error: иначе неудачная отправка порождала бы новое сообщение.
				log.Warn("alert not sent", "err", err)
			}
		}
	}
}

// Handler — журнал, который сообщает о записях уровня Error.
func (n *Notifier) Handler(next slog.Handler) slog.Handler { return handler{Handler: next, n: n} }

type handler struct {
	slog.Handler

	n *Notifier
}

func (h handler) Handle(ctx context.Context, r slog.Record) error {
	if r.Level >= slog.LevelError {
		h.n.Report(r.Message)
	}

	return h.Handler.Handle(ctx, r)
}

func (h handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return handler{Handler: h.Handler.WithAttrs(attrs), n: h.n}
}

func (h handler) WithGroup(name string) slog.Handler {
	return handler{Handler: h.Handler.WithGroup(name), n: h.n}
}
