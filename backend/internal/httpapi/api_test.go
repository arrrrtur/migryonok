package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/arrrrtur/migryonok/backend/internal/report"
	"github.com/arrrrtur/migryonok/backend/internal/storage"
	"github.com/arrrrtur/migryonok/backend/internal/telegram/initdata"
)

const testToken = "1:TEST"

// apiClient — Mini App одного пользователя против реального API и БД.
type apiClient struct {
	t       *testing.T
	pool    *pgxpool.Pool
	reports *fakeReports
	h       http.Handler
	userID  int64
	tz      string
	now     time.Time
}

// newAPI поднимает Server на TEST_DATABASE_URL с фиксированным «сейчас».
// Тест пропускается без базы. Пользователь удаляется до и после теста.
func newAPI(t *testing.T, userID int64, now time.Time) *apiClient {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()

	pool, err := storage.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	if err := storage.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	cleanup := func() { _, _ = pool.Exec(ctx, "DELETE FROM users WHERE id = $1", userID) }
	cleanup()
	t.Cleanup(cleanup)

	reports := &fakeReports{}
	s := &Server{
		Pool: pool, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), BotToken: testToken,
		InitDataTTL: 0, Now: func() time.Time { return now }, Reports: reports,
	}

	return &apiClient{t: t, pool: pool, reports: reports, h: s.Router(), userID: userID, tz: "Europe/Moscow", now: now}
}

func (c *apiClient) initData() string {
	v := url.Values{}
	v.Set("auth_date", strconv.FormatInt(c.now.Unix(), 10))
	v.Set("user", `{"id":`+strconv.FormatInt(c.userID, 10)+`,"first_name":"Тест"}`)
	v.Set("hash", initdata.Sign(v, testToken))

	return v.Encode()
}

// do выполняет запрос и проверяет код; out — куда разобрать JSON-ответ.
func (c *apiClient) do(method, path string, body any, wantCode int, out any) {
	c.t.Helper()

	var rd io.Reader = http.NoBody

	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}

		rd = bytes.NewReader(b)
	}

	req := httptest.NewRequest(method, "/api/v1"+path, rd)
	req.Header.Set("Authorization", "tma "+c.initData())
	req.Header.Set(TimezoneHeader, c.tz)

	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)

	if rec.Code != wantCode {
		c.t.Fatalf("%s %s: code %d, want %d: %s", method, path, rec.Code, wantCode, rec.Body.String())
	}

	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			c.t.Fatalf("%s %s: decode: %v: %s", method, path, err, rec.Body.String())
		}
	}
}

func (c *apiClient) onboard(meds ...map[string]any) {
	c.t.Helper()
	c.do(http.MethodGet, "/me", nil, http.StatusOK, nil)

	if meds == nil {
		meds = []map[string]any{}
	}

	c.do(http.MethodPost, "/onboarding", map[string]any{
		"tz": c.tz, "checkin_time": "21:00", "write_access": true, "medications": meds,
	}, http.StatusOK, nil)
}

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	pool, err := storage.Open(context.Background(), os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	return pool
}

func itoa(id int64) string { return strconv.FormatInt(id, 10) }

// fakeReports запоминает отправленные файлы; blocked имитирует 403 от Bot API.
type fakeReports struct {
	sent    [][]report.File
	blocked bool
}

func (f *fakeReports) SendFiles(_ context.Context, _ int64, files []report.File, _ string) error {
	if f.blocked {
		return ErrBotBlocked
	}

	f.sent = append(f.sent, files)

	return nil
}
