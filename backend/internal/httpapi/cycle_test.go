package httpapi

import (
	"net/http"
	"testing"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
)

func TestCycleTracking(t *testing.T) {
	now := time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC) // 12:00 по Москве
	c := newAPI(t, 910014, now)
	c.onboard()

	var me meResponse

	c.do(http.MethodGet, "/me", nil, http.StatusOK, &me)

	if me.TrackCycle {
		t.Fatal("cycle tracking must be off by default")
	}

	msk, _ := time.LoadLocation("Europe/Moscow")
	for _, day := range []int{3, 9, 10, 17, 22, 26} {
		c.do(http.MethodPost, "/attacks", map[string]any{
			"intensity": 5, "started_at": time.Date(2026, 11, day, 8, 0, 0, 0, msk),
		}, http.StatusCreated, nil)
	}

	// Отметка ставится и снимается независимо от переключателя; повтор идемпотентен.
	c.do(http.MethodPut, "/cycle/starts/2026-11-08", nil, http.StatusNoContent, nil)
	c.do(http.MethodPut, "/cycle/starts/2026-11-08", nil, http.StatusNoContent, nil)
	c.do(http.MethodPut, "/cycle/starts/2026-11-20", nil, http.StatusNoContent, nil)
	c.do(http.MethodDelete, "/cycle/starts/2026-11-20", nil, http.StatusNoContent, nil)
	c.do(http.MethodDelete, "/cycle/starts/2026-11-20", nil, http.StatusNoContent, nil)
	c.do(http.MethodPut, "/cycle/starts/2026-11-27", nil, http.StatusUnprocessableEntity, nil)
	c.do(http.MethodPut, "/cycle/starts/nov-8", nil, http.StatusUnprocessableEntity, nil)

	var (
		cal calendarResponse
		st  diary.Stats
	)

	// Выключено: ни точек, ни карточки.
	c.do(http.MethodGet, "/calendar?month=2026-11", nil, http.StatusOK, &cal)

	for _, d := range cal.Days {
		if d.CycleStart {
			t.Fatalf("cycle start shown while tracking is off: %s", d.Date)
		}
	}

	c.do(http.MethodGet, "/stats?period=1m", nil, http.StatusOK, &st)

	if st.Cycle != nil {
		t.Fatalf("cycle stats while tracking is off: %+v", st.Cycle)
	}

	c.do(http.MethodPatch, "/me", map[string]any{"track_cycle": true}, http.StatusOK, &me)

	if !me.TrackCycle {
		t.Fatal("track_cycle not saved")
	}

	c.do(http.MethodGet, "/calendar?month=2026-11", nil, http.StatusOK, &cal)

	var marked []string

	for _, d := range cal.Days {
		if d.CycleStart {
			marked = append(marked, d.Date)
		}
	}

	if len(marked) != 1 || marked[0] != "2026-11-08" {
		t.Fatalf("calendar cycle starts: %v", marked)
	}

	c.do(http.MethodGet, "/stats?period=1m", nil, http.StatusOK, &st)

	if st.Cycle == nil || *st.Cycle != (diary.CycleShare{InWindow: 2, Attacks: 6, Starts: 1}) {
		t.Fatalf("cycle stats: %+v", st.Cycle)
	}

	// Удаление пользователя каскадно удаляет отметки.
	c.do(http.MethodDelete, "/me", nil, http.StatusNoContent, nil)

	var n int
	if err := c.pool.QueryRow(t.Context(), "SELECT count(*) FROM cycle_starts WHERE user_id = $1", c.userID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("cycle starts left after delete: %d %v", n, err)
	}
}
