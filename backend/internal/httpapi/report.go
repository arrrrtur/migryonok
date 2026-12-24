package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/report"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// ReportSender отправляет PDF пользователю в чат (реализует бот).
type ReportSender interface {
	SendReport(ctx context.Context, chatID int64, filename string, pdf []byte, caption string) error
}

// ErrBotBlocked — бот не может писать пользователю (403 от Bot API).
var ErrBotBlocked = errors.New("bot cannot write to the user")

// reportCooldown — не больше одного отчёта за это время на пользователя.
const reportCooldown = 30 * time.Second

type cooldown struct{ last sync.Map }

// allow отмечает запрос и сообщает, можно ли его выполнить.
func (c *cooldown) allow(userID int64, now time.Time) bool {
	prev, loaded := c.last.LoadOrStore(userID, now)
	if !loaded {
		return true
	}

	if t, _ := prev.(time.Time); now.Sub(t) < reportCooldown {
		return false
	}

	c.last.Store(userID, now)

	return true
}

func (s *Server) postReport(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Period string `json:"period"`
	}
	if !decode(w, r, &in) {
		return
	}

	if s.Reports == nil {
		writeError(w, http.StatusServiceUnavailable, "reports are not configured")
		return
	}

	ctx := r.Context()

	u, err := s.user(ctx)
	if err != nil {
		s.fail(w, r, "get user", err)
		return
	}

	if _, _, err := diary.PeriodWindow(s.Now(), in.Period); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "period must be 1m, 3m or 1y")
		return
	}

	if !s.reportLimit.allow(u.ID, s.Now()) {
		writeError(w, http.StatusTooManyRequests, "report was sent recently")
		return
	}

	pdf, err := s.buildReport(ctx, u, in.Period)
	if err != nil {
		s.reportLimit.last.Delete(u.ID)
		s.fail(w, r, "build report", err)

		return
	}

	name := fmt.Sprintf("migryonok-%s.pdf", diary.LocalDate(s.Now(), loadLocation(u.Tz)).Format(time.DateOnly))

	err = s.Reports.SendReport(ctx, u.ID, name, pdf, "Отчёт для врача из дневника головной боли. Можно переслать врачу.")
	if errors.Is(err, ErrBotBlocked) {
		s.reportLimit.last.Delete(u.ID)
		writeError(w, http.StatusConflict, "bot cannot write to the user")

		return
	}

	if err != nil {
		s.reportLimit.last.Delete(u.ID)
		s.fail(w, r, "send report", err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) buildReport(ctx context.Context, u db.User, period string) ([]byte, error) {
	data, err := s.reportData(ctx, u, period)
	if err != nil {
		return nil, err
	}

	return report.Build(data)
}

// reportData собирает содержимое отчёта за период: одно и то же для PDF и страницы врача.
func (s *Server) reportData(ctx context.Context, u db.User, period string) (report.Data, error) {
	q := db.New(s.Pool)
	loc := loadLocation(u.Tz)

	in, err := s.statsInput(ctx, q, u, period)
	if err != nil {
		return report.Data{}, err
	}

	st, err := diary.ComputeStats(in, period)
	if err != nil {
		return report.Data{}, err
	}

	from, to := dateOnly(st.From), dateOnly(st.To)

	list, err := attacksByDates(ctx, q, u.ID, from, to)
	if err != nil {
		return report.Data{}, err
	}

	attacks, err := attacksJSON(ctx, q, list)
	if err != nil {
		return report.Data{}, err
	}

	stat, err := q.StatAttacks(ctx, db.StatAttacksParams{UserID: u.ID, FromDate: from, ToDate: to})
	if err != nil {
		return report.Data{}, err
	}

	trigByAttack := map[int64][]string{}
	for _, a := range stat {
		trigByAttack[a.ID] = a.Triggers
	}

	data := report.Data{
		Name: u.FirstName, Tz: u.Tz, From: from, To: to, Generated: diary.LocalDate(s.Now(), loc), Stats: st,
	}

	for _, a := range attacks {
		data.Attacks = append(data.Attacks, reportRow(a, trigByAttack[a.ID], loc))
	}

	// Дни с обезболивающими по месяцам периода.
	intakes, err := q.IntakeDays(ctx, db.IntakeDaysParams{UserID: u.ID, FromDate: from, ToDate: to})
	if err != nil {
		return report.Data{}, err
	}

	var d diary.Days
	for _, i := range intakes {
		d.Intakes = append(d.Intakes, diary.DayIntake{Date: i.LocalDate, Kind: i.Kind})
	}

	for m := diary.MonthStart(from); !m.After(to); m = m.AddDate(0, 1, 0) {
		days, _ := d.PillDays(maxDate(m, from), minDate(diary.MonthEnd(m), to))
		data.PillDays = append(data.PillDays, report.MonthDays{Month: report.MonthName(int(m.Month()), m.Year()), Days: len(days)})
	}

	if data.Prep, err = s.reportPrep(ctx, q, u.ID); err != nil {
		return report.Data{}, err
	}

	return data, nil
}

func reportRow(a attackJSON, triggers []string, loc *time.Location) report.Attack {
	start := a.StartedAt.In(loc)
	row := report.Attack{
		Date: start.Format("02.01.06"), Start: start.Format("15:04"), Intensity: int(a.Intensity),
		Triggers: strings.Join(triggers, ", "),
	}

	switch {
	case a.EndUnknown:
		row.Duration = "конец не отмечен"
	case a.EndedAt != nil:
		row.Duration = humanDuration(a.EndedAt.Sub(a.StartedAt))
	default:
		row.Duration = "идёт"
	}

	var zones []string

	for _, z := range a.Zones {
		name := report.ZoneNames[z.ID]
		if z.Level == diary.ZoneEpicenter {
			name += " (сильнее всего)"
		}

		zones = append(zones, name)
	}

	row.Zones = strings.Join(zones, ", ")

	var ch []string
	for _, c := range a.Character {
		ch = append(ch, report.CharacterNames[c])
	}

	row.Character = strings.Join(ch, ", ")

	var meds []string

	for _, i := range a.Intakes {
		m := strings.TrimSpace(i.MedicationName + " " + i.Dose)
		if i.Qty > 1 {
			m += fmt.Sprintf(" ×%d", i.Qty)
		}

		if i.Relief != nil {
			m += " — " + report.ReliefNames[*i.Relief]
		}

		meds = append(meds, m)
	}

	row.Meds = strings.Join(meds, "; ")

	return row
}

func humanDuration(d time.Duration) string {
	h, m := int(d.Hours()), int(d.Minutes())%60

	switch {
	case h == 0:
		return fmt.Sprintf("%d мин", m)
	case m == 0:
		return fmt.Sprintf("%d ч", h)
	default:
		return fmt.Sprintf("%d ч %d мин", h, m)
	}
}

func maxDate(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}

	return b
}

func minDate(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}

	return b
}
