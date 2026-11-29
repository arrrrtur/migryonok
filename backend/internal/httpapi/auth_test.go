package httpapi

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/telegram/initdata"
)

func TestAuth(t *testing.T) {
	const token = "1:T"

	now := time.Date(2026, 11, 29, 18, 0, 0, 0, time.UTC)

	v := url.Values{}
	v.Set("auth_date", strconv.FormatInt(now.Unix(), 10))
	v.Set("user", `{"id":7,"first_name":"A"}`)
	v.Set("hash", initdata.Sign(v, token))

	var gotID int64

	h := Auth(token, time.Hour, func() time.Time { return now })(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotID = InitData(r.Context()).User.ID
	}))

	for name, tc := range map[string]struct {
		header string
		code   int
	}{
		"ok":         {"tma " + v.Encode(), http.StatusOK},
		"no header":  {"", http.StatusUnauthorized},
		"bad prefix": {"Bearer " + v.Encode(), http.StatusUnauthorized},
		"bad hash":   {"tma " + v.Encode() + "x", http.StatusUnauthorized},
	} {
		t.Run(name, func(t *testing.T) {
			gotID = 0

			req := httptest.NewRequest(http.MethodGet, "/api/v1/me", http.NoBody)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}

			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tc.code {
				t.Fatalf("code %d, want %d", rec.Code, tc.code)
			}

			if tc.code == http.StatusOK && gotID != 7 {
				t.Fatalf("user id %d", gotID)
			}
		})
	}
}
