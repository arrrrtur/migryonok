package httpapi

import (
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const (
	// Запуск приложения — около 10 запросов, очередь после долгой работы без сети — несколько десятков.
	userRate  rate.Limit = 3
	userBurst int        = 60
	// Страница врача: отчёт собирается заново на каждый запрос.
	guestRate  rate.Limit = 0.5
	guestBurst int        = 10

	// limiterIdle — через сколько без запросов забывать счётчик: к этому времени он снова полон.
	limiterIdle = 10 * time.Minute
	// limiterMax — предел счётчиков в памяти.
	limiterMax = 10_000
)

// limiter ограничивает частоту запросов по ключу: пользователь или адрес.
type limiter struct {
	rate  rate.Limit
	burst int

	mu    sync.Mutex
	users map[string]*bucket
	swept time.Time
}

type bucket struct {
	*rate.Limiter

	last time.Time
}

func newLimiter(r rate.Limit, burst int) *limiter {
	return &limiter{rate: r, burst: burst, users: map[string]*bucket{}}
}

// allow учитывает запрос; retry — через сколько повторить, если он лишний.
func (l *limiter) allow(key string, now time.Time) (retry time.Duration, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.swept) > limiterIdle || len(l.users) >= limiterMax {
		l.sweep(now)
	}

	b := l.users[key]
	if b == nil {
		b = &bucket{Limiter: rate.NewLimiter(l.rate, l.burst)}
		l.users[key] = b
	}

	b.last = now
	if b.AllowN(now, 1) {
		return 0, true
	}

	return time.Duration(float64(time.Second) / float64(l.rate)), false
}

// sweep забывает тех, кто давно не приходил; если счётчиков всё равно слишком много — всех.
func (l *limiter) sweep(now time.Time) {
	l.swept = now

	for k, b := range l.users {
		if now.Sub(b.last) > limiterIdle {
			delete(l.users, k)
		}
	}

	if len(l.users) >= limiterMax {
		clear(l.users)
	}
}

// limit отвечает 429 на лишние запросы. Приложение оставит действие в очереди и повторит.
func (s *Server) limit(l *limiter, key func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			retry, ok := l.allow(key(r), s.Now())
			if !ok {
				w.Header().Set("Retry-After", strconv.Itoa(max(1, int(retry.Seconds()))))
				writeError(w, http.StatusTooManyRequests, "too many requests")

				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func byUser(r *http.Request) string { return strconv.FormatInt(userID(r.Context()), 10) }

// byAddr — адрес клиента. Последний адрес X-Forwarded-For добавляет наш Caddy, подделать его нельзя;
// из интернета backend напрямую недоступен.
func byAddr(r *http.Request) string {
	if f := r.Header.Get("X-Forwarded-For"); f != "" {
		return strings.TrimSpace(f[strings.LastIndex(f, ",")+1:])
	}

	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}

	return host
}
