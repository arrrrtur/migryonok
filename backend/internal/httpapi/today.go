package httpapi

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// historyDays — насколько далеко назад смотрим для серии без боли.
const historyDays = 400

// unfinishedWindow — о приступах старше не спрашиваем, когда они прошли: этого уже не вспомнить.
const unfinishedWindow = 14 * 24 * time.Hour

type todayResponse struct {
	Streak          int             `json:"streak"`
	BestStreakMonth int             `json:"best_streak_month"`
	Week            []diary.WeekDay `json:"week"`
	PillDays        struct {
		Count int `json:"count"`
		Limit int `json:"limit"`
		// Warning — то же мягкое предупреждение, что в календаре за текущий месяц.
		Warning *diary.PillWarning `json:"warning"`
	} `json:"pill_days"`
	LastAttack   *attackJSON `json:"last_attack"`
	ActiveAttack *attackJSON `json:"active_attack"`
	// UnfinishedAttack — недавний приступ, который закрылся без конца: спросить, когда он прошёл.
	UnfinishedAttack *attackJSON `json:"unfinished_attack"`
	// Pressure — прогноз давления; источника данных пока нет.
	Pressure *struct{} `json:"pressure"`
}

// loadDays собирает дни приступов, приёмы и ответы чек-ина за период. today обрезает идущий приступ.
func loadDays(ctx context.Context, q *db.Queries, userID int64, from, to, today time.Time) (diary.Days, error) {
	var d diary.Days

	pains, err := q.PainDays(ctx, db.PainDaysParams{UserID: userID, FromDate: from, ToDate: to})
	if err != nil {
		return d, err
	}

	for _, p := range pains {
		d.AddAttack(p.FirstDate, p.LastDate, today, int(p.Intensity))
	}

	intakes, err := q.IntakeDays(ctx, db.IntakeDaysParams{UserID: userID, FromDate: from, ToDate: to})
	if err != nil {
		return d, err
	}

	for _, i := range intakes {
		d.Intakes = append(d.Intakes, diary.DayIntake{Date: i.LocalDate, Kind: i.Kind})
	}

	logs, err := q.DayLogs(ctx, db.DayLogsParams{UserID: userID, FromDate: from, ToDate: to})
	if err != nil {
		return d, err
	}

	for _, l := range logs {
		d.Logs = append(d.Logs, diary.DayLog{
			Date: l.LocalDate, HadHeadache: l.HadHeadache, SleepHours: numericPtr(l.SleepHours), Stress: l.Stress,
		})
	}

	return d, nil
}

// pillLimit — порог общей шкалы обезболивающих: по принятым в этом месяце лекарствам, как у
// предупреждения; пока приёмов нет — по аптечке.
func pillLimit(taken int, strict bool, meds []db.Medication) int {
	if taken == 0 {
		strict = slices.ContainsFunc(meds, func(m db.Medication) bool {
			return !m.Archived && (m.Class == diary.MedKindTriptan || m.Class == diary.MedKindCombination)
		})
	}

	return diary.PillLimit(strict)
}

// optionalAttack — приступ для ответа; nil, если запрос ничего не нашёл.
func optionalAttack(ctx context.Context, q *db.Queries, a db.Attack, err error) (*attackJSON, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // «приступа нет» — обычный ответ, а не ошибка
	}

	if err != nil {
		return nil, err
	}

	list, err := attacksJSON(ctx, q, []db.Attack{a})
	if err != nil {
		return nil, err
	}

	return &list[0], nil
}

func (s *Server) getToday(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	u, err := s.user(ctx)
	if err != nil {
		s.fail(w, r, "get user", err)
		return
	}

	now := s.Now().UTC()
	loc := loadLocation(u.Tz)
	today := diary.LocalDate(now, loc)
	from := today.AddDate(0, 0, -historyDays)
	q := db.New(s.Pool)

	d, err := loadDays(ctx, q, u.ID, from, today, today)
	if err != nil {
		s.fail(w, r, "load days", err)
		return
	}

	pain, free := d.PainByDay(), d.PainFreeDays()

	var resp todayResponse

	resp.Streak = diary.Streak(free, pain, today)
	resp.BestStreakMonth = diary.BestStreak(free, today)
	resp.Week = diary.Week(pain, free, today)

	pills, strict := d.PillDays(diary.MonthStart(today), today)
	resp.PillDays.Count = len(pills)
	resp.PillDays.Warning = diary.WarnPills(len(pills), strict)

	meds, err := q.ListMedications(ctx, u.ID)
	if err != nil {
		s.fail(w, r, "medications", err)
		return
	}

	resp.PillDays.Limit = pillLimit(len(pills), strict, meds)

	last, err := q.LastAttack(ctx, u.ID)
	if resp.LastAttack, err = optionalAttack(ctx, q, last, err); err != nil {
		s.fail(w, r, "last attack", err)
		return
	}

	active, err := q.ActiveAttack(ctx, db.ActiveAttackParams{UserID: u.ID, Since: now.Add(-diary.ActiveWindow)})
	if resp.ActiveAttack, err = optionalAttack(ctx, q, active, err); err != nil {
		s.fail(w, r, "active attack", err)
		return
	}

	if resp.ActiveAttack == nil {
		open, err := q.UnfinishedAttack(ctx, db.UnfinishedAttackParams{UserID: u.ID, Since: now.Add(-unfinishedWindow)})
		if resp.UnfinishedAttack, err = optionalAttack(ctx, q, open, err); err != nil {
			s.fail(w, r, "unfinished attack", err)
			return
		}
	}

	writeJSON(w, http.StatusOK, resp)
}
