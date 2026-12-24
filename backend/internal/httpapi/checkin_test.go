package httpapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// Вопрос о пропущенных днях и сон/стресс в чек-ине: SQL, настройка и календарь.
func TestCheckinMissedDaysAndFactors(t *testing.T) {
	now := time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC) // 11:00 по Москве
	c := newAPI(t, 910021, now)
	c.onboard()

	ctx := context.Background()
	q := db.New(c.pool)
	day := func(s string) time.Time { d, _ := time.Parse(time.DateOnly, s); return d }

	// Приступ 30 ноября записан в приложении, 29-го уже есть ответ «болела».
	started := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	c.do(http.MethodPost, "/attacks", map[string]any{"intensity": 5, "started_at": started, "duration_bucket": "1to4h"}, http.StatusCreated, nil)

	if err := q.UpsertDayLog(ctx, db.UpsertDayLogParams{UserID: c.userID, LocalDate: day("2026-11-29"), HadHeadache: true}); err != nil {
		t.Fatal(err)
	}

	known, err := q.KnownDays(ctx, db.KnownDaysParams{UserID: c.userID, FromDate: day("2026-11-20"), ToDate: day("2026-12-01")})
	if err != nil || len(known) != 2 {
		t.Fatalf("known days: %v %v", known, err)
	}

	// «Все дни без боли» за 28.11–01.12: записываются только 28-е и 1-е.
	n, err := q.FillPainFreeDays(ctx, db.FillPainFreeDaysParams{UserID: c.userID, FromDate: day("2026-11-28"), ToDate: day("2026-12-01")})
	if err != nil || n != 2 {
		t.Fatalf("fill: %d %v", n, err)
	}

	logs, err := q.DayLogs(ctx, db.DayLogsParams{UserID: c.userID, FromDate: day("2026-11-28"), ToDate: day("2026-12-01")})
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]bool{}
	for _, l := range logs {
		got[l.LocalDate.Format(time.DateOnly)] = l.HadHeadache
	}

	if len(got) != 3 || got["2026-11-28"] || !got["2026-11-29"] || got["2026-12-01"] {
		t.Fatalf("logs after fill: %v", got)
	}

	if _, ok := got["2026-11-30"]; ok {
		t.Fatal("day with attack must not get a pain-free log")
	}

	// Сон и стресс за 1 декабря видны в календаре; без строки дня ничего не пишется.
	hours, _ := diary.SleepNormal.Hours()
	if n, err := q.SetDayLogSleep(ctx, db.SetDayLogSleepParams{UserID: c.userID, LocalDate: day("2026-12-01"), SleepHours: hours}); err != nil || n != 1 {
		t.Fatalf("sleep: %d %v", n, err)
	}

	if n, err := q.SetDayLogStress(ctx, db.SetDayLogStressParams{UserID: c.userID, LocalDate: day("2026-12-01"), Stress: 1}); err != nil || n != 1 {
		t.Fatalf("stress: %d %v", n, err)
	}

	if n, err := q.SetDayLogStress(ctx, db.SetDayLogStressParams{UserID: c.userID, LocalDate: day("2026-12-02"), Stress: 1}); err != nil || n != 0 {
		t.Fatalf("stress without log: %d %v", n, err)
	}

	var cal calendarResponse

	c.do(http.MethodGet, "/calendar?month=2026-12", nil, http.StatusOK, &cal)

	d1 := cal.Days[0]
	if d1.SleepHours == nil || *d1.SleepHours != 7 || d1.Stress == nil || *d1.Stress != 1 || !d1.PainFree {
		t.Fatalf("calendar day: %+v", d1)
	}

	if d2 := cal.Days[1]; d2.SleepHours != nil || d2.Stress != nil {
		t.Fatalf("empty day: %+v", d2)
	}

	// Маркер «уже спрошено» хранится у пользователя.
	if err := q.SetUserMissedAskedThrough(ctx, db.SetUserMissedAskedThroughParams{ID: c.userID, MissedAskedThrough: day("2026-12-01")}); err != nil {
		t.Fatal(err)
	}

	u, err := q.GetUser(ctx, c.userID)
	if err != nil || u.MissedAskedThrough == nil || !u.MissedAskedThrough.Equal(day("2026-12-01")) {
		t.Fatalf("asked through: %v %v", u.MissedAskedThrough, err)
	}

	// Настройка «Сон и стресс»: по умолчанию включена, выключается и включается через API.
	var st remindersJSON

	c.do(http.MethodGet, "/reminders", nil, http.StatusOK, &st)

	if !st.CheckinFactors.Enabled {
		t.Fatalf("factors default: %+v", st)
	}

	c.do(http.MethodPatch, "/reminders", map[string]any{"checkin_factors": map[string]any{"enabled": false}}, http.StatusOK, &st)

	if st.CheckinFactors.Enabled || !st.DailyCheckin.Enabled || !st.MedFollowup.Enabled {
		t.Fatalf("factors off: %+v", st)
	}

	if u, _ := q.GetUser(ctx, c.userID); u.NotifyCheckinFactors {
		t.Fatal("flag not stored")
	}
}
