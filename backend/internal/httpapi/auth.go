package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/telegram/initdata"
)

type ctxKey struct{}

// AuthHeaderPrefix — префикс заголовка: фронт шлёт "Authorization: tma <initDataRaw>".
const AuthHeaderPrefix = "tma "

// TimezoneHeader — заголовок, в котором фронт шлёт IANA-зону устройства из
// Intl.DateTimeFormat().resolvedOptions().timeZone (в initData её нет).
const TimezoneHeader = "X-Timezone"

// Auth проверяет подпись initData и кладёт данные в контекст запроса.
func Auth(botToken string, ttl time.Duration, now func() time.Time) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := r.Header.Get("Authorization")
			if !strings.HasPrefix(h, AuthHeaderPrefix) {
				writeError(w, http.StatusUnauthorized, "missing init data")
				return
			}

			data, err := initdata.Validate(strings.TrimPrefix(h, AuthHeaderPrefix), botToken, ttl, now())
			if err != nil {
				// Причина отказа (просрочена, не та подпись…) нужна для разбора жалоб «не грузится».
				// Сама initData в лог не попадает.
				slog.WarnContext(r.Context(), "auth: init data rejected", "err", err)

				msg := "invalid init data"
				if errors.Is(err, initdata.ErrExpired) {
					msg = "init data expired"
				}

				writeError(w, http.StatusUnauthorized, msg)

				return
			}

			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, data)))
		})
	}
}

// InitData достаёт проверенные данные из контекста (только за Auth).
func InitData(ctx context.Context) initdata.Data {
	d, _ := ctx.Value(ctxKey{}).(initdata.Data)
	return d
}
