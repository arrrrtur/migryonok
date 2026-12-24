package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/report"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// ReportSender отправляет файлы пользователю в чат одним сообщением (реализует бот).
type ReportSender interface {
	SendFiles(ctx context.Context, chatID int64, files []report.File, caption string) error
}

// ErrBotBlocked — бот не может писать пользователю (403 от Bot API).
var ErrBotBlocked = errors.New("bot cannot write to the user")

// reportCooldown — не больше одного PDF и одного набора таблиц за это время на пользователя.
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

// recentAttacks — столько последних приступов показывает экран «Врачу»; в PDF все.
const recentAttacks = 5

type prepJSON struct {
	Midas     *prepMidasJSON `json:"midas"`
	VisitAt   *time.Time     `json:"visit_at"`
	Questions []string       `json:"questions"`
}

type prepMidasJSON struct {
	Score int    `json:"score"`
	Date  string `json:"date"`
}

type reportJSON struct {
	diary.Report
	Prep prepJSON `json:"prep"`
	// RecentAttacks — последние приступы периода, новые первыми.
	RecentAttacks []attackJSON `json:"recent_attacks"`
}

// getReport — отчёт врачу на экране: те же данные, что в PDF.
func (s *Server) getReport(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(s.Pool)

	u, err := s.user(ctx)
	if err != nil {
		s.fail(w, r, "get user", err)
		return
	}

	rep, err := s.computeReport(ctx, q, u, r.URL.Query().Get("period"))
	if errors.Is(err, diary.ErrPeriod) {
		writeError(w, http.StatusUnprocessableEntity, badPeriod)
		return
	}

	if err != nil {
		s.fail(w, r, "report", err)
		return
	}

	list, err := attacksByDates(ctx, q, u.ID, dateOnly(rep.From), dateOnly(rep.To))
	if err != nil {
		s.fail(w, r, "report attacks", err)
		return
	}

	list = list[max(0, len(list)-recentAttacks):]
	slices.Reverse(list)

	attacks, err := attacksJSON(ctx, q, list)
	if err != nil {
		s.fail(w, r, "report attacks", err)
		return
	}

	p, err := s.reportPrep(ctx, q, u.ID)
	if err != nil {
		s.fail(w, r, "report prep", err)
		return
	}

	out := reportJSON{Report: rep, RecentAttacks: attacks, Prep: prepJSON{VisitAt: p.VisitAt, Questions: p.Questions}}
	if p.Midas != nil {
		out.Prep.Midas = &prepMidasJSON{Score: p.Midas.Score, Date: p.Midas.Date.Format(time.DateOnly)}
	}

	writeJSON(w, http.StatusOK, out)
}

const badPeriod = "period must be 1m, 3m or 1y"

func (s *Server) postReport(w http.ResponseWriter, r *http.Request) {
	s.sendReport(w, r, &s.reportLimit, "Отчёт для врача из дневника головной боли. Можно переслать врачу.",
		func(ctx context.Context, u db.User, period string) ([]report.File, error) {
			pdf, err := s.buildReport(ctx, u, period)
			if err != nil {
				return nil, err
			}

			return []report.File{{Name: fmt.Sprintf("migryonok-%s.pdf", s.localToday(u)), Data: pdf}}, nil
		})
}

func (s *Server) postReportCSV(w http.ResponseWriter, r *http.Request) {
	s.sendReport(w, r, &s.tablesLimit, "Таблицы дневника: приступы, приёмы лекарств и дни. В таблице приступов есть ваши заметки.", s.reportTables)
}

func (s *Server) localToday(u db.User) string {
	return diary.LocalDate(s.Now(), loadLocation(u.Tz)).Format(time.DateOnly)
}

// sendReport собирает файлы за период из тела запроса и отправляет их в чат с ботом.
func (s *Server) sendReport(
	w http.ResponseWriter, r *http.Request, limit *cooldown, caption string,
	build func(ctx context.Context, u db.User, period string) ([]report.File, error),
) {
	var in struct {
		Period string `json:"period"`
	}
	if !decode(w, r, &in) {
		return
	}

	if _, _, err := diary.PeriodWindow(s.Now(), in.Period); err != nil {
		writeError(w, http.StatusUnprocessableEntity, badPeriod)
		return
	}

	s.sendFiles(w, r, limit, caption, func(ctx context.Context, u db.User) ([]report.File, error) {
		return build(ctx, u, in.Period)
	})
}

// sendFiles собирает файлы и отправляет их в чат, не чаще reportCooldown.
func (s *Server) sendFiles(
	w http.ResponseWriter, r *http.Request, limit *cooldown, caption string,
	build func(ctx context.Context, u db.User) ([]report.File, error),
) {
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

	if !limit.allow(u.ID, s.Now()) {
		writeError(w, http.StatusTooManyRequests, "report was sent recently")
		return
	}

	files, err := build(ctx, u)
	if err != nil {
		limit.last.Delete(u.ID)
		s.fail(w, r, "build report", err)

		return
	}

	err = s.Reports.SendFiles(ctx, u.ID, files, caption)
	if errors.Is(err, ErrBotBlocked) {
		limit.last.Delete(u.ID)
		writeError(w, http.StatusConflict, "bot cannot write to the user")

		return
	}

	if err != nil {
		limit.last.Delete(u.ID)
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

// computeReport считает итоги периода: одни и те же для экрана, PDF и страницы врача.
func (s *Server) computeReport(ctx context.Context, q *db.Queries, u db.User, period string) (diary.Report, error) {
	in := diary.StatsInput{Today: diary.LocalDate(s.Now(), loadLocation(u.Tz))}

	cur, _, err := diary.PeriodWindow(in.Today, period)
	if err != nil {
		return diary.Report{}, err
	}

	if err := loadStats(ctx, q, u, cur[0], &in); err != nil {
		return diary.Report{}, err
	}

	return diary.ComputeReport(in, period)
}

// reportData собирает содержимое PDF и страницы врача.
func (s *Server) reportData(ctx context.Context, u db.User, period string) (report.Data, error) {
	q := db.New(s.Pool)
	loc := loadLocation(u.Tz)

	rep, err := s.computeReport(ctx, q, u, period)
	if err != nil {
		return report.Data{}, err
	}

	attacks, triggers, err := reportAttacks(ctx, q, u.ID, rep)
	if err != nil {
		return report.Data{}, err
	}

	data := report.Data{Name: u.FirstName, Tz: u.Tz, Generated: diary.LocalDate(s.Now(), loc), Report: rep}
	for _, a := range attacks {
		data.Attacks = append(data.Attacks, reportRow(a, triggers[a.ID], loc))
	}

	data.Prep, err = s.reportPrep(ctx, q, u.ID)

	return data, err
}

// reportAttacks — все приступы отчёта и названия их триггеров.
func reportAttacks(ctx context.Context, q *db.Queries, userID int64, rep diary.Report) ([]attackJSON, map[int64][]string, error) {
	from, to := dateOnly(rep.From), dateOnly(rep.To)

	list, err := attacksByDates(ctx, q, userID, from, to)
	if err != nil {
		return nil, nil, err
	}

	attacks, err := attacksJSON(ctx, q, list)
	if err != nil {
		return nil, nil, err
	}

	stat, err := q.StatAttacks(ctx, db.StatAttacksParams{UserID: userID, FromDate: from, ToDate: to})
	if err != nil {
		return nil, nil, err
	}

	triggers := make(map[int64][]string, len(stat))
	for _, a := range stat {
		triggers[a.ID] = a.Triggers
	}

	return attacks, triggers, nil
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

	row.Zones, row.Character = zoneText(a.Zones), names(a.Character, report.CharacterNames)

	row.Meds = medsText(a.Intakes)

	return row
}

func zoneText(zones []diary.Zone) string {
	out := make([]string, 0, len(zones))

	for _, z := range zones {
		name := report.ZoneNames[z.ID]
		if z.Level == diary.ZoneEpicenter {
			name += " (сильнее всего)"
		}

		out = append(out, name)
	}

	return strings.Join(out, ", ")
}

func names(codes []string, by map[string]string) string {
	out := make([]string, len(codes))
	for i, c := range codes {
		out[i] = by[c]
	}

	return strings.Join(out, ", ")
}

func medsText(intakes []intakeJSON) string {
	out := make([]string, 0, len(intakes))

	for _, i := range intakes {
		m := strings.TrimSpace(i.MedicationName + " " + i.Dose)
		if i.Qty > 1 {
			m += fmt.Sprintf(" ×%d", i.Qty)
		}

		if i.Relief != nil {
			m += " — " + report.ReliefNames[*i.Relief]
		}

		out = append(out, m)
	}

	return strings.Join(out, "; ")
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

func minDate(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}

	return b
}
