package httpapi

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestPainFreeDays(t *testing.T) {
	now := time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC) // 12:00 по Москве
	c := newAPI(t, 910015, now)
	c.onboard()

	ctx := context.Background()
	msk, _ := time.LoadLocation("Europe/Moscow")

	c.do(http.MethodPost, "/attacks", map[string]any{
		"intensity": 5, "started_at": time.Date(2026, 11, 10, 8, 0, 0, 0, msk),
	}, http.StatusCreated, nil)

	// «Болела» из чек-ина без приступа за 5-е, с ответом о сне.
	_, err := c.pool.Exec(ctx, `INSERT INTO day_logs (user_id, local_date, had_headache, sleep_hours)
		VALUES ($1, '2026-11-05', true, 7)`, c.userID)
	if err != nil {
		t.Fatal(err)
	}

	// Пустой день: отметка ставится, повтор идемпотентен.
	c.do(http.MethodPut, "/days/2026-11-03/pain-free", nil, http.StatusNoContent, nil)
	c.do(http.MethodPut, "/days/2026-11-03/pain-free", nil, http.StatusNoContent, nil)
	// Сегодня можно, завтра и мусор — нет, день с приступом — 409.
	c.do(http.MethodPut, "/days/2026-11-26/pain-free", nil, http.StatusNoContent, nil)
	c.do(http.MethodPut, "/days/2026-11-27/pain-free", nil, http.StatusUnprocessableEntity, nil)
	c.do(http.MethodPut, "/days/nov-3/pain-free", nil, http.StatusUnprocessableEntity, nil)
	c.do(http.MethodPut, "/days/2026-11-10/pain-free", nil, http.StatusConflict, nil)

	day := func(cal calendarResponse, date string) calendarDay {
		t.Helper()

		for _, d := range cal.Days {
			if d.Date == date {
				return d
			}
		}

		t.Fatalf("no day %s", date)

		return calendarDay{}
	}

	var cal calendarResponse

	c.do(http.MethodGet, "/calendar?month=2026-11", nil, http.StatusOK, &cal)

	if d := day(cal, "2026-11-05"); !d.HadPain || d.PainFree || d.MaxIntensity != nil {
		t.Fatalf("5th: want had_pain without intensity, got %+v", d)
	}

	if d := day(cal, "2026-11-10"); !d.HadPain || d.MaxIntensity == nil || d.PainFree {
		t.Fatalf("10th: attack day, got %+v", d)
	}

	if d := day(cal, "2026-11-03"); !d.PainFree || d.HadPain {
		t.Fatalf("3rd: want pain free, got %+v", d)
	}

	if d := day(cal, "2026-11-04"); d.PainFree || d.HadPain {
		t.Fatalf("4th: want no data, got %+v", d)
	}

	// «Болела» → «не болела»: сон сохраняется. Снять отметку «болела» нельзя.
	c.do(http.MethodDelete, "/days/2026-11-05/pain-free", nil, http.StatusNoContent, nil)
	c.do(http.MethodGet, "/calendar?month=2026-11", nil, http.StatusOK, &cal)

	if d := day(cal, "2026-11-05"); !d.HadPain {
		t.Fatalf("5th: unmark must keep «had headache», got %+v", d)
	}

	c.do(http.MethodPut, "/days/2026-11-05/pain-free", nil, http.StatusNoContent, nil)
	c.do(http.MethodGet, "/calendar?month=2026-11", nil, http.StatusOK, &cal)

	if d := day(cal, "2026-11-05"); !d.PainFree || d.HadPain || d.SleepHours == nil || *d.SleepHours != 7 {
		t.Fatalf("5th: want pain free with sleep kept, got %+v", d)
	}

	// Снятие: день снова без данных, повтор не ошибка.
	c.do(http.MethodDelete, "/days/2026-11-03/pain-free", nil, http.StatusNoContent, nil)
	c.do(http.MethodDelete, "/days/2026-11-03/pain-free", nil, http.StatusNoContent, nil)
	c.do(http.MethodGet, "/calendar?month=2026-11", nil, http.StatusOK, &cal)

	if d := day(cal, "2026-11-03"); d.PainFree || d.HadPain {
		t.Fatalf("3rd: want no data after unmark, got %+v", d)
	}
}
