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

// FollowupDelay — через сколько после приёма бот спрашивает «помогло?».
const FollowupDelay = 2 * time.Hour

var reliefValues = []string{"full", "partial", "none"}

// errUnknownMedication — лекарства нет в аптечке пользователя.
var errUnknownMedication = badInput{"unknown medication"}

// createIntake записывает приём и, если нужно, разовый вопрос «помогло?» на taken_at + 2 ч:
// только для обезболивающих, только если бот может писать и момент ещё не прошёл.
func (s *Server) createIntake(ctx context.Context, q *db.Queries, u db.User, attackID *int64, in intakeInput) (db.MedIntake, error) {
	now := s.Now().UTC()
	taken := or(in.TakenAt, now).UTC()

	i, err := q.CreateIntake(ctx, db.CreateIntakeParams{
		UserID: u.ID, MedicationID: in.MedicationID, AttackID: attackID, TakenAt: taken, Tz: u.Tz,
		LocalDate: diary.LocalDate(taken, loadLocation(u.Tz)), Qty: or(in.Qty, 1),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return i, errUnknownMedication
	}

	if err != nil {
		return i, err
	}

	med, err := q.GetMedication(ctx, db.GetMedicationParams{ID: in.MedicationID, UserID: u.ID})
	if err != nil {
		return i, err
	}

	fire := taken.Add(FollowupDelay)
	if med.Class == medPreventive || !u.WriteAccess || !u.NotifyMedFollowup || !fire.After(now) {
		return i, nil
	}

	_, err = q.CreateOneShotReminder(ctx, db.CreateOneShotReminderParams{
		UserID: u.ID, Kind: kindMedFollowup, Tz: u.Tz, MedIntakeID: &i.ID, AttackID: attackID, NextFireAt: fire,
	})

	return i, err
}

func intakeRowJSON(i db.GetIntakeRow) intakeJSON {
	return intakeJSON{
		ID: i.ID, AttackID: i.AttackID, MedicationID: i.MedicationID, MedicationName: i.MedicationName,
		Dose: i.Dose, Qty: i.Qty, TakenAt: i.TakenAt, Relief: i.Relief,
	}
}

// postIntake — приём лекарства к приступу (тихий режим, редактирование записи).
func (s *Server) postIntake(w http.ResponseWriter, r *http.Request) {
	attackID, ok := idParam(w, r)
	if !ok {
		return
	}

	var in intakeInput
	if !decode(w, r, &in) {
		return
	}

	if in.Qty != nil && (*in.Qty < 1 || *in.Qty > maxQty) {
		writeError(w, http.StatusUnprocessableEntity, "bad qty")
		return
	}

	ctx := r.Context()

	u, err := s.user(ctx)
	if err != nil {
		s.fail(w, r, "get user", err)
		return
	}

	var row db.GetIntakeRow

	err = s.inTx(ctx, func(q *db.Queries) error {
		if _, err := q.GetAttack(ctx, db.GetAttackParams{ID: attackID, UserID: u.ID}); err != nil {
			return err
		}

		i, err := s.createIntake(ctx, q, u, &attackID, in)
		if err != nil {
			return err
		}

		row, err = q.GetIntake(ctx, db.GetIntakeParams{ID: i.ID, UserID: u.ID})

		return err
	})
	if s.badOrFail(w, r, "create intake", err) {
		return
	}

	writeJSON(w, http.StatusCreated, intakeRowJSON(row))
}

// patchIntake меняет количество или ответ «помогло?» (тогда вопрос из бота больше не нужен).
func (s *Server) patchIntake(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}

	var in struct {
		Qty    *int16  `json:"qty"`
		Relief *string `json:"relief"`
	}

	raw, ok := decodeWithKeys(w, r, &in)
	if !ok {
		return
	}

	if in.Qty != nil && (*in.Qty < 1 || *in.Qty > maxQty) || in.Relief != nil && !slices.Contains(reliefValues, *in.Relief) {
		writeError(w, http.StatusUnprocessableEntity, "bad qty or relief")
		return
	}

	ctx := r.Context()
	uid := userID(ctx)

	var row db.GetIntakeRow

	err := s.inTx(ctx, func(q *db.Queries) error {
		cur, err := q.GetIntake(ctx, db.GetIntakeParams{ID: id, UserID: uid})
		if err != nil {
			return err
		}

		relief := cur.Relief
		if _, ok := raw["relief"]; ok {
			relief = in.Relief
		}

		if err := q.UpdateIntake(ctx, db.UpdateIntakeParams{ID: id, UserID: uid, Qty: or(in.Qty, cur.Qty), Relief: relief}); err != nil {
			return err
		}

		if relief != nil {
			if err := q.DisableIntakeFollowup(ctx, &id); err != nil {
				return err
			}
		}

		row, err = q.GetIntake(ctx, db.GetIntakeParams{ID: id, UserID: uid})

		return err
	})
	if s.badOrFail(w, r, "update intake", err) {
		return
	}

	writeJSON(w, http.StatusOK, intakeRowJSON(row))
}

func (s *Server) deleteIntake(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}

	n, err := db.New(s.Pool).DeleteIntake(r.Context(), db.DeleteIntakeParams{ID: id, UserID: userID(r.Context())})
	if err != nil {
		s.fail(w, r, "delete intake", err)
		return
	}

	if n == 0 {
		writeError(w, http.StatusNotFound, "not found")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// badOrFail отвечает 422 на badInput, иначе как fail. Возвращает true, если ответ уже записан.
func (s *Server) badOrFail(w http.ResponseWriter, r *http.Request, op string, err error) bool {
	if err == nil {
		return false
	}

	if bad, ok := errors.AsType[badInput](err); ok {
		writeError(w, http.StatusUnprocessableEntity, bad.msg)
		return true
	}

	s.fail(w, r, op, err)

	return true
}

// RestDelay — «Лягу полежать, напомни через час».
const RestDelay = time.Hour

// postRest создаёт разовое напоминание через час для идущего приступа.
func (s *Server) postRest(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}

	ctx := r.Context()

	u, err := s.user(ctx)
	if err != nil {
		s.fail(w, r, "get user", err)
		return
	}

	fire := s.Now().UTC().Add(RestDelay)

	err = s.inTx(ctx, func(q *db.Queries) error {
		a, err := q.GetAttack(ctx, db.GetAttackParams{ID: id, UserID: u.ID})
		if err != nil {
			return err
		}

		if a.EndedAt != nil {
			return badInput{"attack is over"}
		}

		_, err = q.CreateOneShotReminder(ctx, db.CreateOneShotReminderParams{
			UserID: u.ID, Kind: kindRestCheck, Tz: u.Tz, AttackID: &a.ID, NextFireAt: fire,
		})

		return err
	})
	if s.badOrFail(w, r, "rest reminder", err) {
		return
	}

	writeJSON(w, http.StatusCreated, map[string]time.Time{"fire_at": fire})
}
