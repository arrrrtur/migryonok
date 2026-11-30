package httpapi

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/arrrrtur/migryonok/backend/internal/reminders"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// Типы лекарств. В БД колонка называется class.
const (
	medTriptan    = "triptan"
	medNSAID      = "nsaid"
	medAnalgesic  = "analgesic"
	medPreventive = "preventive"
	medOther      = "other"
)

var medKinds = map[string]bool{medTriptan: true, medNSAID: true, medAnalgesic: true, medPreventive: true, medOther: true}

// Лимиты дней в месяц по умолчанию (AAFP 2020): триптаны 10, остальные обезболивающие 15.
const (
	triptanLimitDays   = 10
	analgesicLimitDays = 15
)

func defaultLimit(kind string) *int16 {
	var v int16

	switch kind {
	case medPreventive:
		return nil
	case medTriptan:
		v = triptanLimitDays
	default:
		v = analgesicLimitDays
	}

	return &v
}

type medReminderJSON struct {
	Enabled   bool   `json:"enabled"`
	LocalTime string `json:"local_time"`
}

type medicationJSON struct {
	ID               int64            `json:"id"`
	Name             string           `json:"name"`
	Dose             string           `json:"dose"`
	Kind             string           `json:"kind"`
	MonthlyLimitDays *int16           `json:"monthly_limit_days"`
	Archived         bool             `json:"archived"`
	DaysThisMonth    int              `json:"days_this_month"`
	LastTakenAt      *time.Time       `json:"last_taken_at"`
	Reminder         *medReminderJSON `json:"reminder"`
}

type medicationInput struct {
	Name             *string `json:"name"`
	Dose             *string `json:"dose"`
	Kind             *string `json:"kind"`
	MonthlyLimitDays *int16  `json:"monthly_limit_days"`
	Archived         *bool   `json:"archived"`
}

const maxMedName = 80

func (in medicationInput) validate(create bool) string {
	if create && (in.Name == nil || in.Kind == nil) {
		return "name and kind are required"
	}

	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" || utf8.RuneCountInString(n) > maxMedName {
			return "bad name"
		}
	}

	if in.Kind != nil && !medKinds[*in.Kind] {
		return "bad kind"
	}

	if in.Dose != nil && utf8.RuneCountInString(*in.Dose) > maxMedName {
		return "bad dose"
	}

	if in.MonthlyLimitDays != nil && (*in.MonthlyLimitDays < 1 || *in.MonthlyLimitDays > 31) {
		return "bad monthly_limit_days"
	}

	return ""
}

func createMedication(ctx context.Context, q *db.Queries, userID int64, in medicationInput) (db.Medication, error) {
	limit := in.MonthlyLimitDays
	if limit == nil {
		limit = defaultLimit(*in.Kind)
	}

	dose := ""
	if in.Dose != nil {
		dose = strings.TrimSpace(*in.Dose)
	}

	return q.CreateMedication(ctx, db.CreateMedicationParams{
		UserID: userID, Name: strings.TrimSpace(*in.Name), Class: *in.Kind,
		DefaultDose: dose, MonthlyLimitDays: limit,
	})
}

// monthRange — первый и последний день текущего месяца в зоне пользователя.
func monthRange(now time.Time, loc *time.Location) (from, to time.Time) {
	today := localDay(now, loc)
	from = time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)

	return from, today
}

// medicationsJSON собирает аптечку с днями приёма в этом месяце и напоминаниями профилактики.
func (s *Server) medicationsJSON(ctx context.Context, q *db.Queries, u db.User, list []db.Medication) ([]medicationJSON, error) {
	from, to := monthRange(s.Now(), loadLocation(u.Tz))

	days, err := q.MedicationDays(ctx, db.MedicationDaysParams{UserID: u.ID, FromDate: from, ToDate: to})
	if err != nil {
		return nil, err
	}

	byMed := make(map[int64]int, len(days))
	for _, d := range days {
		byMed[d.MedicationID] = int(d.Days)
	}

	last, err := q.MedicationLastTaken(ctx, u.ID)
	if err != nil {
		return nil, err
	}

	lastBy := make(map[int64]time.Time, len(last))
	for _, l := range last {
		lastBy[l.MedicationID] = l.LastTakenAt
	}

	rems, err := q.ListMedicationReminders(ctx, u.ID)
	if err != nil {
		return nil, err
	}

	remByMed := make(map[int64]db.Reminder, len(rems))
	for _, r := range rems {
		if r.MedicationID != nil {
			remByMed[*r.MedicationID] = r
		}
	}

	out := make([]medicationJSON, 0, len(list))
	for _, m := range list {
		j := medicationJSON{
			ID: m.ID, Name: m.Name, Dose: m.DefaultDose, Kind: m.Class,
			MonthlyLimitDays: m.MonthlyLimitDays, Archived: m.Archived, DaysThisMonth: byMed[m.ID],
		}
		if at, ok := lastBy[m.ID]; ok {
			j.LastTakenAt = &at
		}

		if m.Class == medPreventive {
			j.Reminder = &medReminderJSON{Enabled: false, LocalTime: "09:00"}

			if r, ok := remByMed[m.ID]; ok {
				lt, _ := reminders.FromPgTime(r.LocalTime)
				j.Reminder = &medReminderJSON{Enabled: r.Enabled, LocalTime: lt.String()}
			}
		}

		out = append(out, j)
	}

	return out, nil
}

func (s *Server) listMedications(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	u, err := s.user(ctx)
	if err != nil {
		s.fail(w, r, "get user", err)
		return
	}

	q := db.New(s.Pool)

	list, err := q.ListMedications(ctx, u.ID)
	if err != nil {
		s.fail(w, r, "list medications", err)
		return
	}

	out, err := s.medicationsJSON(ctx, q, u, list)
	if err != nil {
		s.fail(w, r, "medications json", err)
		return
	}

	writeJSON(w, http.StatusOK, out)
}

// oneMedication отвечает одним лекарством в формате аптечки.
func (s *Server) oneMedication(w http.ResponseWriter, r *http.Request, m db.Medication) {
	ctx := r.Context()

	u, err := s.user(ctx)
	if err != nil {
		s.fail(w, r, "get user", err)
		return
	}

	out, err := s.medicationsJSON(ctx, db.New(s.Pool), u, []db.Medication{m})
	if err != nil {
		s.fail(w, r, "medications json", err)
		return
	}

	writeJSON(w, http.StatusOK, out[0])
}

func (s *Server) postMedication(w http.ResponseWriter, r *http.Request) {
	var in medicationInput
	if !decode(w, r, &in) {
		return
	}

	if msg := in.validate(true); msg != "" {
		writeError(w, http.StatusUnprocessableEntity, msg)
		return
	}

	m, err := createMedication(r.Context(), db.New(s.Pool), userID(r.Context()), in)
	if err != nil {
		s.fail(w, r, "create medication", err)
		return
	}

	s.oneMedication(w, r, m)
}

func (s *Server) patchMedication(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}

	// monthly_limit_days может прийти явным null («без лимита»): смотрим, какие поля пришли.
	var in medicationInput

	raw, ok := decodeWithKeys(w, r, &in)
	if !ok {
		return
	}

	if msg := in.validate(false); msg != "" {
		writeError(w, http.StatusUnprocessableEntity, msg)
		return
	}

	ctx := r.Context()
	q := db.New(s.Pool)

	m, err := q.GetMedication(ctx, db.GetMedicationParams{ID: id, UserID: userID(ctx)})
	if err != nil {
		s.fail(w, r, "get medication", err)
		return
	}

	p := db.UpdateMedicationParams{
		ID: m.ID, UserID: m.UserID, Name: m.Name, Class: m.Class, DefaultDose: m.DefaultDose,
		MonthlyLimitDays: m.MonthlyLimitDays, Archived: m.Archived,
	}
	if in.Name != nil {
		p.Name = strings.TrimSpace(*in.Name)
	}

	if in.Dose != nil {
		p.DefaultDose = strings.TrimSpace(*in.Dose)
	}

	if in.Kind != nil && *in.Kind != m.Class {
		p.Class = *in.Kind
		p.MonthlyLimitDays = defaultLimit(p.Class)
	}

	if _, present := raw["monthly_limit_days"]; present {
		p.MonthlyLimitDays = in.MonthlyLimitDays
	}

	if in.Archived != nil {
		p.Archived = *in.Archived
	}

	m, err = q.UpdateMedication(ctx, p)
	if err != nil {
		s.fail(w, r, "update medication", err)
		return
	}

	s.oneMedication(w, r, m)
}

// putMedicationReminder включает, выключает или переносит ежедневное напоминание профилактики.
func (s *Server) putMedicationReminder(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}

	var body medReminderJSON
	if !decode(w, r, &body) {
		return
	}

	lt, err := reminders.ParseLocalTime(body.LocalTime)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "bad local_time")
		return
	}

	ctx := r.Context()

	u, err := s.user(ctx)
	if err != nil {
		s.fail(w, r, "get user", err)
		return
	}

	var med db.Medication

	err = s.inTx(ctx, func(q *db.Queries) error {
		med, err = q.GetMedication(ctx, db.GetMedicationParams{ID: id, UserID: u.ID})
		if err != nil {
			return err
		}

		if med.Class != medPreventive {
			writeError(w, http.StatusUnprocessableEntity, "only preventive medications have reminders")
			return errBadRequest
		}

		return upsertRecurring(ctx, q, u.ID, kindPreventive, &med.ID, lt, reminders.EveryDay, u.Tz,
			body.Enabled && u.WriteAccess, s.Now())
	})
	if err != nil {
		s.fail(w, r, "medication reminder", err)
		return
	}

	s.oneMedication(w, r, med)
}
