package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestQuestionText(t *testing.T) {
	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		{"  Сколько ещё продолжать эренумаб? ", "Сколько ещё продолжать эренумаб?", true},
		{"   ", "", false},
		{strings.Repeat("я", 300), strings.Repeat("я", 300), true},
		{strings.Repeat("я", 301), "", false},
	}
	for _, tt := range tests {
		got, ok := questionText(tt.in)
		if ok != tt.ok || ok && got != tt.want {
			t.Errorf("%q: got %q %v", tt.in, got, ok)
		}
	}
}

// Публичная страница без базы: мусорный токен — 404 и заголовки безопасности, без похода в БД.
func TestDoctorPageBadToken(t *testing.T) {
	s := &Server{BotToken: testToken}

	for _, path := range []string{"/d/short", "/d/" + strings.Repeat("!", 43), "/d/short/pdf"} {
		rec := httptest.NewRecorder()
		s.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, http.NoBody))

		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: code %d", path, rec.Code)
		}

		if !strings.Contains(rec.Body.String(), "Ссылка недействительна") {
			t.Errorf("%s: body %q", path, rec.Body.String())
		}

		for k, v := range map[string]string{"Cache-Control": "no-store", "Referrer-Policy": "no-referrer", "X-Robots-Tag": "noindex, nofollow"} {
			if got := rec.Header().Get(k); got != v {
				t.Errorf("%s: %s = %q", path, k, got)
			}
		}
	}
}

type visitResp struct {
	Visit *struct {
		VisitAt time.Time `json:"visit_at"`
		Tz      string    `json:"tz"`
	} `json:"visit"`
	ReminderAt *time.Time `json:"reminder_at"`
	Questions  []struct {
		ID   int64  `json:"id"`
		Text string `json:"text"`
		Done bool   `json:"done"`
	} `json:"questions"`
}

func TestMidasAPI(t *testing.T) {
	now := time.Date(2026, 12, 3, 18, 0, 0, 0, time.UTC)
	c := newAPI(t, 900001, now)
	c.onboard()

	var st struct {
		Results []struct {
			Score     int    `json:"score"`
			LocalDate string `json:"local_date"`
		} `json:"results"`
		Due  bool `json:"due"`
		Hint struct {
			PainDays   int `json:"pain_days"`
			ImpactDays int `json:"impact_days"`
		} `json:"hint"`
	}

	c.do(http.MethodGet, "/midas", nil, http.StatusOK, &st)

	if !st.Due || len(st.Results) != 0 {
		t.Fatalf("пустая история: %+v", st)
	}

	c.do(http.MethodPost, "/attacks", map[string]any{"intensity": 5, "started_at": "2026-11-20T10:00:00Z", "impact": "reduced"}, http.StatusCreated, nil)
	c.do(http.MethodPost, "/attacks", map[string]any{"intensity": 3, "started_at": "2026-11-22T10:00:00Z", "impact": "normal"}, http.StatusCreated, nil)

	c.do(http.MethodPost, "/midas", map[string]any{"answers": []int{2, 3, 1, 4, 0}}, http.StatusCreated, nil)
	c.do(http.MethodPost, "/midas", map[string]any{"answers": []int{2, 3, 1, 4}}, http.StatusUnprocessableEntity, nil)
	c.do(http.MethodPost, "/midas", map[string]any{"answers": []int{93, 0, 0, 0, 0}}, http.StatusUnprocessableEntity, nil)

	c.do(http.MethodGet, "/midas", nil, http.StatusOK, &st)

	if st.Due || len(st.Results) != 1 || st.Results[0].Score != 10 || st.Results[0].LocalDate != "2026-12-03" {
		t.Fatalf("после прохождения: %+v", st)
	}

	if st.Hint.PainDays != 2 || st.Hint.ImpactDays != 1 {
		t.Errorf("подсказка: %d дней с болью, %d мешала, want 2 и 1", st.Hint.PainDays, st.Hint.ImpactDays)
	}
}

func TestVisitAPI(t *testing.T) {
	now := time.Date(2026, 12, 3, 18, 0, 0, 0, time.UTC)
	c := newAPI(t, 900002, now)
	c.onboard()

	var v visitResp

	c.do(http.MethodGet, "/visit", nil, http.StatusOK, &v)

	if v.Visit != nil || v.ReminderAt != nil || len(v.Questions) != 0 {
		t.Fatalf("пусто: %+v", v)
	}

	c.do(http.MethodPut, "/visit", map[string]any{"visit_at": "2026-12-01T08:00:00Z"}, http.StatusUnprocessableEntity, nil)

	// 15 декабря 11:00 по Москве → напоминание 12 декабря 11:00 (08:00 UTC).
	c.do(http.MethodPut, "/visit", map[string]any{"visit_at": "2026-12-15T08:00:00Z"}, http.StatusOK, &v)

	if v.Visit == nil || v.Visit.Tz != "Europe/Moscow" || v.ReminderAt == nil || !v.ReminderAt.Equal(time.Date(2026, 12, 12, 8, 0, 0, 0, time.UTC)) {
		t.Fatalf("дата приёма: %+v %v", v.Visit, v.ReminderAt)
	}

	// Перенос на послезавтра: старое напоминание выключено, нового нет.
	c.do(http.MethodPut, "/visit", map[string]any{"visit_at": "2026-12-05T08:00:00Z"}, http.StatusOK, &v)

	if v.ReminderAt != nil {
		t.Fatalf("напоминание при приёме через 2 дня: %v", v.ReminderAt)
	}

	var enabled int
	if err := c.pool.QueryRow(t.Context(), "SELECT count(*) FROM reminders WHERE user_id = $1 AND kind = 'visit_prep' AND enabled", c.userID).Scan(&enabled); err != nil || enabled != 0 {
		t.Fatalf("включённых visit_prep: %d, %v", enabled, err)
	}

	c.do(http.MethodPut, "/visit", map[string]any{"visit_at": "2026-12-15T08:00:00Z"}, http.StatusOK, &v)
	c.do(http.MethodDelete, "/visit", nil, http.StatusOK, &v)

	if v.Visit != nil || v.ReminderAt != nil {
		t.Fatalf("после удаления: %+v", v)
	}

	// Вопросы.
	var q1, q2 struct {
		ID int64 `json:"id"`
	}

	c.do(http.MethodPost, "/visit/questions", map[string]any{"text": " Можно ли суматриптан чаще? "}, http.StatusCreated, &q1)
	c.do(http.MethodPost, "/visit/questions", map[string]any{"text": "Сколько ещё продолжать эренумаб?"}, http.StatusCreated, &q2)
	c.do(http.MethodPost, "/visit/questions", map[string]any{"text": "  "}, http.StatusUnprocessableEntity, nil)
	c.do(http.MethodPatch, "/visit/questions/"+itoa(q1.ID), map[string]any{"done": true}, http.StatusOK, nil)
	c.do(http.MethodPatch, "/visit/questions/999999999", map[string]any{"done": true}, http.StatusNotFound, nil)

	c.do(http.MethodGet, "/visit", nil, http.StatusOK, &v)

	if len(v.Questions) != 2 || v.Questions[0].Text != "Можно ли суматриптан чаще?" || !v.Questions[0].Done || v.Questions[1].Done {
		t.Fatalf("вопросы: %+v", v.Questions)
	}

	c.do(http.MethodDelete, "/visit/questions", nil, http.StatusNoContent, nil)
	c.do(http.MethodGet, "/visit", nil, http.StatusOK, &v)

	if len(v.Questions) != 1 || v.Questions[0].ID != q2.ID {
		t.Fatalf("после «Убрать отмеченные»: %+v", v.Questions)
	}

	c.do(http.MethodDelete, "/visit/questions/"+itoa(q2.ID), nil, http.StatusNoContent, nil)
	c.do(http.MethodDelete, "/visit/questions/"+itoa(q2.ID), nil, http.StatusNotFound, nil)

	for i := range maxQuestions {
		c.do(http.MethodPost, "/visit/questions", map[string]any{"text": "вопрос " + itoa(int64(i))}, http.StatusCreated, nil)
	}

	c.do(http.MethodPost, "/visit/questions", map[string]any{"text": "лишний"}, http.StatusUnprocessableEntity, nil)
}

// get — запрос к публичной странице врача (без initData).
func (c *apiClient) get(path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, http.NoBody))

	return rec
}

func TestDoctorLink(t *testing.T) {
	now := time.Date(2026, 12, 3, 18, 0, 0, 0, time.UTC)
	c := newAPI(t, 900003, now)
	c.onboard()

	type linkResp struct {
		Link *struct {
			URL       string    `json:"url"`
			Period    string    `json:"period"`
			ExpiresAt time.Time `json:"expires_at"`
		} `json:"link"`
	}

	var l linkResp

	c.do(http.MethodGet, "/doctor-link", nil, http.StatusOK, &l)

	if l.Link != nil {
		t.Fatalf("ссылки ещё нет: %+v", l.Link)
	}

	c.do(http.MethodPost, "/visit/questions", map[string]any{"text": "Вопрос <b>к врачу</b>"}, http.StatusCreated, nil)
	c.do(http.MethodPost, "/midas", map[string]any{"answers": []int{5, 4, 3, 2, 0}}, http.StatusCreated, nil)
	c.do(http.MethodPost, "/doctor-link", nil, http.StatusCreated, &l)

	if l.Link == nil || !strings.HasPrefix(l.Link.URL, "/d/") || !l.Link.ExpiresAt.Equal(now.Add(7*24*time.Hour)) {
		t.Fatalf("ссылка: %+v", l.Link)
	}

	if l.Link.Period != "3m" {
		t.Fatalf("без периода в запросе ссылка за 3 месяца: %q", l.Link.Period)
	}

	first := l.Link.URL

	var again linkResp

	c.do(http.MethodGet, "/doctor-link", nil, http.StatusOK, &again)

	if again.Link == nil || again.Link.URL != first {
		t.Fatalf("ссылка должна показываться снова: %+v", again.Link)
	}

	rec := c.get(first)
	body := rec.Body.String()

	if rec.Code != http.StatusOK || !strings.Contains(body, "MIDAS: 14 баллов") || !strings.Contains(body, "Вопрос &lt;b&gt;к врачу&lt;/b&gt;") {
		t.Fatalf("страница врача: %d %s", rec.Code, body)
	}

	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("страница врача не должна кэшироваться")
	}

	if pdf := c.get(first + "/pdf"); pdf.Code != http.StatusOK || !strings.HasPrefix(pdf.Body.String(), "%PDF-") {
		t.Fatalf("pdf: %d", pdf.Code)
	}

	// Новая ссылка отзывает прежнюю.
	c.do(http.MethodPost, "/doctor-link", map[string]any{"period": "1y"}, http.StatusCreated, &l)
	c.do(http.MethodPost, "/doctor-link", map[string]any{"period": "5y"}, http.StatusUnprocessableEntity, nil)

	if l.Link.Period != "1y" {
		t.Fatalf("период ссылки: %q", l.Link.Period)
	}

	if l.Link.URL == first || c.get(first).Code != http.StatusNotFound || c.get(l.Link.URL).Code != http.StatusOK {
		t.Fatal("новая ссылка должна отозвать прежнюю")
	}

	// Отзыв действует сразу.
	c.do(http.MethodDelete, "/doctor-link", nil, http.StatusNoContent, nil)

	if rec := c.get(l.Link.URL); rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "MIDAS") {
		t.Fatalf("отозванная ссылка: %d", rec.Code)
	}

	c.do(http.MethodGet, "/doctor-link", nil, http.StatusOK, &l)

	if l.Link != nil {
		t.Fatal("после отзыва ссылки нет")
	}

	// Через 7 дней и минуту ссылка не работает.
	c.do(http.MethodPost, "/doctor-link", nil, http.StatusCreated, &l)

	late := newAPI(t, 900004, now.Add(7*24*time.Hour+time.Minute))
	if late.get(l.Link.URL).Code != http.StatusNotFound {
		t.Fatal("просроченная ссылка должна отвечать 404")
	}

	// Удаление всех данных удаляет и ссылки.
	c.do(http.MethodDelete, "/me", nil, http.StatusNoContent, nil)

	if c.get(l.Link.URL).Code != http.StatusNotFound {
		t.Fatal("после удаления данных ссылка должна отвечать 404")
	}
}
