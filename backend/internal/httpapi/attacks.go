package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/journal"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

type intakeJSON struct {
	ID             int64     `json:"id"`
	AttackID       *int64    `json:"attack_id"`
	MedicationID   int64     `json:"medication_id"`
	MedicationName string    `json:"medication_name"`
	Dose           string    `json:"dose"`
	Qty            int16     `json:"qty"`
	TakenAt        time.Time `json:"taken_at"`
	Relief         *string   `json:"relief"`
}

type attackJSON struct {
	ID        int64      `json:"id"`
	StartedAt time.Time  `json:"started_at"`
	EndedAt   *time.Time `json:"ended_at"`
	// EndUnknown — приступ не идёт, но точный конец неизвестен: EndedAt тогда показывать нельзя.
	EndUnknown bool `json:"end_unknown"`
	// LastDate — последний день боли; null, пока приступ идёт.
	LastDate       *string `json:"last_date"`
	LocalDate      string  `json:"local_date"`
	Tz             string  `json:"tz"`
	DurationBucket *string `json:"duration_bucket"`
	// Intensity — максимум замеров.
	Intensity int16 `json:"intensity"`
	// Readings — замеры боли от начала до конца приступа.
	Readings []diary.Reading `json:"readings"`
	// SeenAt — последняя отметка, что болит: начало, замер, приём, «Ещё болит» в чате.
	SeenAt        time.Time    `json:"seen_at"`
	Zones         []diary.Zone `json:"zones"`
	SidePattern   *string      `json:"side_pattern"`
	Radiates      []string     `json:"radiates"`
	Character     []string     `json:"character"`
	Symptoms      []string     `json:"symptoms"`
	Impact        *string      `json:"impact"`
	AuraTypes     []string     `json:"aura_types"`
	AuraDuration  *string      `json:"aura_duration"`
	AuraTiming    *string      `json:"aura_timing"`
	TriggerIDs    []int64      `json:"trigger_ids"`
	Note          string       `json:"note"`
	QuietModeUsed bool         `json:"quiet_mode_used"`
	Intakes       []intakeJSON `json:"intakes"`
}

// attackInput — тело POST и PATCH. В PATCH отсутствующее поле не меняется, явный null в
// необязательном поле-перечислении очищает его.
type attackInput struct {
	StartedAt      *time.Time    `json:"started_at"`
	EndedAt        *time.Time    `json:"ended_at"`
	DurationBucket *string       `json:"duration_bucket"`
	Intensity      *int16        `json:"intensity"`
	Zones          *[]diary.Zone `json:"zones"`
	SidePattern    *string       `json:"side_pattern"`
	Radiates       *[]string     `json:"radiates"`
	Character      *[]string     `json:"character"`
	Symptoms       *[]string     `json:"symptoms"`
	Impact         *string       `json:"impact"`
	AuraTypes      *[]string     `json:"aura_types"`
	AuraDuration   *string       `json:"aura_duration"`
	AuraTiming     *string       `json:"aura_timing"`
	TriggerIDs     *[]int64      `json:"trigger_ids"`
	Note           *string       `json:"note"`
	QuietModeUsed  *bool         `json:"quiet_mode_used"`
	Intakes        []intakeInput `json:"intakes"`
	// ClientID — UUID записи на клиенте (только POST): повтор с тем же ClientID возвращает уже
	// созданный приступ, а не второй. Нужен очереди записей без сети.
	ClientID *string `json:"client_id"`
	// End — закончить приступ сейчас (только PATCH).
	End bool `json:"end"`
	// EndDismissed — «Не помню» на вопрос, когда прошёл приступ (только PATCH).
	EndDismissed *bool `json:"end_dismissed"`
}

type intakeInput struct {
	MedicationID int64      `json:"medication_id"`
	Qty          *int16     `json:"qty"`
	TakenAt      *time.Time `json:"taken_at"`
	// ClientID — UUID приёма на клиенте: повтор запроса не создаёт второй приём.
	ClientID *string `json:"client_id"`
}

// clockSkew — на сколько часы телефона могут спешить: момент ещё позже — ошибка.
const clockSkew = 5 * time.Minute

func (in intakeInput) validate(now time.Time) error {
	if in.Qty != nil && (*in.Qty < 1 || *in.Qty > maxQty) {
		return errors.New("bad qty")
	}

	if in.TakenAt != nil && in.TakenAt.After(now.Add(clockSkew)) {
		return errors.New("taken_at in the future")
	}

	_, err := parseClientID(or(in.ClientID, ""))

	return err
}

const (
	maxNote     = 2000
	maxTriggers = 30
	maxIntakes  = 10
	maxQty      = 20
)

func (in *attackInput) validate(now time.Time) error {
	if in.Intensity != nil {
		if err := diary.ValidateIntensity(int(*in.Intensity)); err != nil {
			return err
		}
	}

	if in.Zones != nil {
		if err := diary.ValidateZones(*in.Zones); err != nil {
			return err
		}
	}

	checks := []error{
		diary.ValidateEnum("duration_bucket", in.DurationBucket, diary.DurationBuckets),
		diary.ValidateEnum("side_pattern", in.SidePattern, diary.SidePatterns),
		diary.ValidateEnum("impact", in.Impact, diary.Impacts),
		diary.ValidateEnum("aura_duration", in.AuraDuration, diary.AuraDurations),
		diary.ValidateEnum("aura_timing", in.AuraTiming, diary.AuraTimings),
	}
	for _, set := range []struct {
		name    string
		v       *[]string
		allowed []string
	}{
		{"radiates", in.Radiates, diary.Radiates},
		{"character", in.Character, diary.Characters},
		{"symptoms", in.Symptoms, diary.Symptoms},
		{"aura_types", in.AuraTypes, diary.AuraTypes},
	} {
		if set.v != nil {
			checks = append(checks, diary.ValidateSet(set.name, *set.v, set.allowed))
		}
	}

	if err := errors.Join(checks...); err != nil {
		return err
	}

	if in.ClientID != nil {
		if _, err := parseClientID(*in.ClientID); err != nil {
			return err
		}
	}

	if in.Note != nil && utf8.RuneCountInString(*in.Note) > maxNote {
		return errors.New("note too long")
	}

	if in.TriggerIDs != nil && len(*in.TriggerIDs) > maxTriggers {
		return errors.New("too many triggers")
	}

	if len(in.Intakes) > maxIntakes {
		return errors.New("too many intakes")
	}

	// Запись «на будущее» — почти наверняка ошибка часов.
	if in.StartedAt != nil && in.StartedAt.After(now.Add(clockSkew)) {
		return errors.New("started_at in the future")
	}

	if in.EndedAt != nil && in.EndedAt.After(now.Add(clockSkew)) {
		return errors.New("ended_at in the future")
	}

	if in.StartedAt != nil && in.EndedAt != nil && in.EndedAt.Before(*in.StartedAt) {
		return errors.New("ended_at before started_at")
	}

	for _, i := range in.Intakes {
		if err := i.validate(now); err != nil {
			return err
		}
	}

	return nil
}

// parseClientID разбирает UUID клиента; пустая строка — то же, что его отсутствие.
func parseClientID(s string) (pgtype.UUID, error) {
	var id pgtype.UUID
	if s == "" {
		return id, nil
	}

	if err := id.Scan(s); err != nil {
		return id, errors.New("bad client_id")
	}

	return id, nil
}

func or[T any](p *T, def T) T {
	if p != nil {
		return *p
	}

	return def
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}

	return s
}

// attacksJSON собирает приступы с приёмами и триггерами двумя запросами.
func attacksJSON(ctx context.Context, q *db.Queries, list []db.Attack) ([]attackJSON, error) {
	ids := make([]int64, len(list))
	for i, a := range list {
		ids[i] = a.ID
	}

	trs, err := q.ListAttackTriggers(ctx, ids)
	if err != nil {
		return nil, err
	}

	byAttack := map[int64][]int64{}
	for _, t := range trs {
		byAttack[t.AttackID] = append(byAttack[t.AttackID], t.TriggerID)
	}

	intakes, err := q.ListIntakesByAttacks(ctx, ids)
	if err != nil {
		return nil, err
	}

	intakesBy := map[int64][]intakeJSON{}

	for _, i := range intakes {
		if i.AttackID != nil {
			intakesBy[*i.AttackID] = append(intakesBy[*i.AttackID], intakeJSON{
				ID: i.ID, AttackID: i.AttackID, MedicationID: i.MedicationID, MedicationName: i.MedicationName,
				Dose: i.Dose, Qty: i.Qty, TakenAt: i.TakenAt, Relief: i.Relief,
			})
		}
	}

	points, err := q.ListReadings(ctx, ids)
	if err != nil {
		return nil, err
	}

	readings := map[int64][]diary.Reading{}
	for _, p := range points {
		readings[p.AttackID] = append(readings[p.AttackID], diary.Reading{At: p.At, Intensity: int(p.Intensity)})
	}

	out := make([]attackJSON, 0, len(list))

	for _, a := range list {
		j := attackJSON{
			ID: a.ID, StartedAt: a.StartedAt, EndedAt: a.EndedAt, EndUnknown: a.EndUnknown,
			LastDate: formatDate(a.LastDate), LocalDate: a.LocalDate.Format(time.DateOnly),
			Tz: a.Tz, DurationBucket: a.DurationBucket, Intensity: a.Intensity, SidePattern: a.SidePattern,
			Radiates: nonNil(a.Radiates), Character: nonNil(a.Character), Symptoms: nonNil(a.Symptoms),
			Impact: a.Impact, AuraTypes: nonNil(a.AuraTypes), AuraDuration: a.AuraDuration, AuraTiming: a.AuraTiming,
			TriggerIDs: nonNil(byAttack[a.ID]), Note: a.Note, QuietModeUsed: a.QuietModeUsed,
			Intakes: nonNil(intakesBy[a.ID]), Readings: nonNil(readings[a.ID]), SeenAt: journal.Seen(a),
		}
		if err := json.Unmarshal(a.Zones, &j.Zones); err != nil {
			return nil, err
		}

		out = append(out, j)
	}

	return out, nil
}

func (s *Server) writeAttack(w http.ResponseWriter, r *http.Request, q *db.Queries, a db.Attack, status int) {
	list, err := attacksJSON(r.Context(), q, []db.Attack{a})
	if err != nil {
		s.fail(w, r, "attack json", err)
		return
	}

	writeJSON(w, status, list[0])
}

func (s *Server) postAttack(w http.ResponseWriter, r *http.Request) {
	var in attackInput
	if !decode(w, r, &in) {
		return
	}

	now := s.Now().UTC()

	if in.Intensity == nil {
		writeError(w, http.StatusUnprocessableEntity, "intensity is required")
		return
	}

	if err := in.validate(now); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	ctx := r.Context()

	u, err := s.user(ctx)
	if err != nil {
		s.fail(w, r, "get user", err)
		return
	}

	loc := loadLocation(u.Tz)
	started := or(in.StartedAt, now).UTC()

	end := journal.ChipEnd(started, started, in.DurationBucket, now, loc)
	if in.EndedAt != nil {
		if in.EndedAt.Before(started) {
			writeError(w, http.StatusUnprocessableEntity, "ended_at before started_at")
			return
		}

		end = journal.NewEnd(started, started, diary.End{At: new(in.EndedAt.UTC())}, in.DurationBucket, now, loc)
	}

	zones, _ := json.Marshal(nonNil(or(in.Zones, nil)))
	symptoms := nonNil(or(in.Symptoms, nil))
	aura := auraOf(symptoms, auraFields{Types: nonNil(or(in.AuraTypes, nil)), Duration: in.AuraDuration, Timing: in.AuraTiming})

	clientID, _ := parseClientID(or(in.ClientID, "")) // формат проверен в validate

	var (
		a       db.Attack
		existed bool
	)

	err = s.inTx(ctx, func(q *db.Queries) error {
		a, existed, err = journal.Start(ctx, q, db.CreateAttackParams{
			UserID: u.ID, StartedAt: started, EndedAt: end.At, EndUnknown: end.Unknown, LastDate: end.LastDate,
			Tz: u.Tz, LocalDate: diary.LocalDate(started, loc), Intensity: *in.Intensity, DurationBucket: end.Bucket, Zones: zones, SidePattern: in.SidePattern,
			Radiates: nonNil(or(in.Radiates, nil)), Character: nonNil(or(in.Character, nil)),
			Symptoms: symptoms, Note: strings.TrimSpace(or(in.Note, "")),
			QuietModeUsed: or(in.QuietModeUsed, false), Impact: in.Impact,
			AuraTypes: aura.Types, AuraDuration: aura.Duration, AuraTiming: aura.Timing, ClientID: clientID,
		})
		if err != nil || existed { // повтор: триггеры и приёмы созданы вместе с приступом
			return err
		}

		if in.TriggerIDs != nil {
			if err := q.AddAttackTriggers(ctx, db.AddAttackTriggersParams{AttackID: a.ID, TriggerIds: *in.TriggerIDs, UserID: u.ID}); err != nil {
				return err
			}
		}

		for _, i := range in.Intakes {
			if _, err := s.createIntake(ctx, q, u, &a.ID, i); err != nil {
				return err
			}
		}

		// Приёмы могли продлить приступ с неизвестным концом.
		a, err = q.GetAttack(ctx, db.GetAttackParams{ID: a.ID, UserID: u.ID})

		return err
	})
	if s.badOrFail(w, r, "create attack", err) {
		return
	}

	status := http.StatusCreated
	if existed {
		status = http.StatusOK
	}

	s.writeAttack(w, r, db.New(s.Pool), a, status)
}

func (s *Server) getAttack(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}

	q := db.New(s.Pool)

	a, err := q.GetAttack(r.Context(), db.GetAttackParams{ID: id, UserID: userID(r.Context())})
	if err != nil {
		s.fail(w, r, "get attack", err)
		return
	}

	s.writeAttack(w, r, q, a, http.StatusOK)
}

// patchAttack частично обновляет приступ. Явный null в ended_at, duration_bucket и side_pattern
// очищает поле; смена силы меняет максимум замеров (journal.Update).
func (s *Server) patchAttack(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}

	var in attackInput

	raw, ok := decodeWithKeys(w, r, &in)
	if !ok {
		return
	}

	now := s.Now().UTC()
	if err := in.validate(now); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	if len(in.Intakes) > 0 {
		writeError(w, http.StatusUnprocessableEntity, "use POST /attacks/{id}/intakes")
		return
	}

	ctx := r.Context()
	uid := userID(ctx)

	var a db.Attack

	err := s.inTx(ctx, func(q *db.Queries) error {
		if err := q.LockUser(ctx, uid); err != nil {
			return err
		}

		cur, err := q.GetAttack(ctx, db.GetAttackParams{ID: id, UserID: uid})
		if err != nil {
			return err
		}

		p, err := mergeAttack(cur, in, raw, now)
		if err != nil {
			return err
		}

		if err := checkReopen(ctx, q, cur, p); err != nil {
			return err
		}

		if err := journal.Update(ctx, q, cur, p); err != nil {
			return err
		}

		if a, err = q.GetAttack(ctx, db.GetAttackParams{ID: id, UserID: uid}); err != nil {
			return err
		}

		if in.TriggerIDs == nil {
			return nil
		}

		if err := q.ClearAttackTriggers(ctx, a.ID); err != nil {
			return err
		}

		return q.AddAttackTriggers(ctx, db.AddAttackTriggersParams{AttackID: a.ID, TriggerIds: *in.TriggerIDs, UserID: uid})
	})

	if errors.Is(err, errOtherOngoing) {
		writeError(w, http.StatusConflict, "another attack is ongoing")
		return
	}

	if s.badOrFail(w, r, "update attack", err) {
		return
	}

	s.writeAttack(w, r, db.New(s.Pool), a, http.StatusOK)
}

// auraFields — подробности ауры приступа.
type auraFields struct {
	Types    []string
	Duration *string
	Timing   *string
}

// auraOf оставляет подробности ауры, только если аура отмечена в симптомах.
func auraOf(symptoms []string, f auraFields) auraFields {
	if !diary.HasAura(symptoms) {
		return auraFields{Types: []string{}}
	}

	f.Types = nonNil(f.Types)

	return f
}

type badInput struct{ msg string }

func (b badInput) Error() string { return b.msg }

// errOtherOngoing — возобновить приступ нельзя: идёт другой.
var errOtherOngoing = errors.New("httpapi: another attack is ongoing")

// checkReopen не даёт завершённому приступу снова стать идущим, пока идёт другой.
func checkReopen(ctx context.Context, q *db.Queries, cur db.Attack, p db.UpdateAttackParams) error {
	if !journal.Over(cur) || p.EndedAt != nil || p.EndUnknown {
		return nil
	}

	other, err := q.HasOtherOngoing(ctx, db.HasOtherOngoingParams{UserID: cur.UserID, ID: cur.ID})
	if err == nil && other {
		err = errOtherOngoing
	}

	return err
}

// mergeEnd — конец приступа после PATCH. ended_at важнее чипа. Чип, равный сохранённому, конец не
// меняет: старые версии приложения присылают его при любой правке. started — новое начало.
func mergeEnd(cur db.Attack, in attackInput, has func(string) bool, started, now time.Time) journal.End {
	loc := loadLocation(cur.Tz)
	seen := latest(started, journal.Seen(cur))
	chosen := cur.DurationBucket

	if has("duration_bucket") && in.DurationBucket != nil {
		chosen = in.DurationBucket
	}

	sameChip := cur.DurationBucket != nil && chosen != nil && *chosen == *cur.DurationBucket
	noChip := chosen == nil || cur.DurationBucket == nil && !has("duration_bucket")

	switch {
	case in.End && !journal.Over(cur):
		at := now
		if at.Before(started) {
			at = started
		}

		return journal.NewEnd(started, seen, diary.End{At: &at}, nil, now, loc)
	case in.EndedAt != nil:
		return journal.NewEnd(started, seen, diary.End{At: new(in.EndedAt.UTC())}, chosen, now, loc)
	case has("ended_at") && (!cur.EndUnknown || !sameChip && !noChip):
		return journal.ChipEnd(started, seen, chosen, now, loc)
	case sameChip || noChip:
		return journal.NewEnd(started, seen, diary.End{At: cur.EndedAt, Unknown: cur.EndUnknown}, chosen, now, loc)
	default:
		return journal.ChipEnd(started, seen, chosen, now, loc)
	}
}

// latest — более поздний из двух моментов.
func latest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}

	return a
}

// mergeAttack накладывает частичный PATCH на текущую запись.
func mergeAttack(cur db.Attack, in attackInput, raw map[string]json.RawMessage, now time.Time) (db.UpdateAttackParams, error) {
	p := db.UpdateAttackParams{
		ID: cur.ID, UserID: cur.UserID, StartedAt: cur.StartedAt, EndedAt: cur.EndedAt, LocalDate: cur.LocalDate,
		Intensity: cur.Intensity, DurationBucket: cur.DurationBucket, Zones: cur.Zones, SidePattern: cur.SidePattern,
		Radiates: cur.Radiates, Character: cur.Character, Symptoms: cur.Symptoms, Note: cur.Note,
		QuietModeUsed: cur.QuietModeUsed, Impact: cur.Impact,
		AuraTypes: cur.AuraTypes, AuraDuration: cur.AuraDuration, AuraTiming: cur.AuraTiming,
	}
	has := func(k string) bool { _, ok := raw[k]; return ok }

	if in.StartedAt != nil {
		p.StartedAt = in.StartedAt.UTC()
		p.LocalDate = diary.LocalDate(p.StartedAt, loadLocation(cur.Tz))
	}

	end := mergeEnd(cur, in, has, p.StartedAt, now)
	if end.At != nil && !end.Unknown && end.At.Before(p.StartedAt) {
		return p, badInput{"ended_at before started_at"}
	}

	p.EndedAt, p.EndUnknown, p.DurationBucket, p.LastDate = end.At, end.Unknown, end.Bucket, end.LastDate

	p.Intensity = or(in.Intensity, p.Intensity)
	p.EndDismissed = or(in.EndDismissed, cur.EndDismissed)

	if in.Zones != nil {
		p.Zones, _ = json.Marshal(*in.Zones)
	}

	if has("side_pattern") {
		p.SidePattern = in.SidePattern
	}

	p.Radiates = or(in.Radiates, p.Radiates)
	p.Character = or(in.Character, p.Character)
	p.Symptoms = or(in.Symptoms, p.Symptoms)

	if has("impact") {
		p.Impact = in.Impact
	}

	aura := auraFields{Types: or(in.AuraTypes, p.AuraTypes), Duration: p.AuraDuration, Timing: p.AuraTiming}
	if has("aura_duration") {
		aura.Duration = in.AuraDuration
	}

	if has("aura_timing") {
		aura.Timing = in.AuraTiming
	}

	aura = auraOf(p.Symptoms, aura)
	p.AuraTypes, p.AuraDuration, p.AuraTiming = aura.Types, aura.Duration, aura.Timing

	if in.Note != nil {
		p.Note = strings.TrimSpace(*in.Note)
	}

	p.QuietModeUsed = or(in.QuietModeUsed, p.QuietModeUsed)

	return p, nil
}

func (s *Server) deleteAttack(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}

	n, err := db.New(s.Pool).DeleteAttack(r.Context(), db.DeleteAttackParams{ID: id, UserID: userID(r.Context())})
	if err != nil {
		s.fail(w, r, "delete attack", err)
		return
	}

	if n == 0 {
		writeError(w, http.StatusNotFound, "not found")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// attacksByDates — приступы, хотя бы один день которых попадает в [from, to].
func attacksByDates(ctx context.Context, q *db.Queries, userID int64, from, to time.Time) ([]db.Attack, error) {
	rows, err := q.ListAttacksByDates(ctx, db.ListAttacksByDatesParams{UserID: userID, FromDate: from, ToDate: to})
	if err != nil {
		return nil, err
	}

	out := make([]db.Attack, len(rows))
	for i, r := range rows {
		out[i] = r.Attack
	}

	return out, nil
}

// listAttacks — приступы за диапазон локальных дат ?from=YYYY-MM-DD&to=YYYY-MM-DD (до 400 дней).
func (s *Server) listAttacks(w http.ResponseWriter, r *http.Request) {
	from, err1 := time.Parse(time.DateOnly, r.URL.Query().Get("from"))
	to, err2 := time.Parse(time.DateOnly, r.URL.Query().Get("to"))

	if err1 != nil || err2 != nil || to.Before(from) || to.Sub(from) > 400*24*time.Hour {
		writeError(w, http.StatusUnprocessableEntity, "bad from/to")
		return
	}

	ctx := r.Context()
	q := db.New(s.Pool)

	list, err := attacksByDates(ctx, q, userID(ctx), from, to)
	if err != nil {
		s.fail(w, r, "list attacks", err)
		return
	}

	out, err := attacksJSON(ctx, q, list)
	if err != nil {
		s.fail(w, r, "attacks json", err)
		return
	}

	writeJSON(w, http.StatusOK, out)
}
