package httpapi

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/journal"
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

	clientID, _ := parseClientID(or(in.ClientID, "")) // формат проверен в validate

	i, existed, err := journal.Take(ctx, q, u.ID, u.Tz, journal.Intake{
		MedicationID: in.MedicationID, AttackID: attackID, TakenAt: taken, Qty: or(in.Qty, 1), ClientID: clientID,
	})
	if errors.Is(err, journal.ErrUnknownMedication) {
		return i, errUnknownMedication
	}

	if err != nil || existed {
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
	if ok {
		s.saveIntake(w, r, &attackID)
	}
}

// postLooseIntake — приём обезболивающего без приступа.
func (s *Server) postLooseIntake(w http.ResponseWriter, r *http.Request) { s.saveIntake(w, r, nil) }

func (s *Server) saveIntake(w http.ResponseWriter, r *http.Request, attackID *int64) {
	var in intakeInput
	if !decode(w, r, &in) {
		return
	}

	if err := in.validate(s.Now().UTC()); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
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
		if attackID != nil {
			if _, err := q.GetAttack(ctx, db.GetAttackParams{ID: *attackID, UserID: u.ID}); err != nil {
				return err
			}
		}

		i, err := s.createIntake(ctx, q, u, attackID, in)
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

// patchIntake меняет количество, время приёма или ответ «помогло?» (тогда вопрос из бота больше не нужен).
func (s *Server) patchIntake(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}

	var in struct {
		Qty     *int16     `json:"qty"`
		Relief  *string    `json:"relief"`
		TakenAt *time.Time `json:"taken_at"`
	}

	raw, ok := decodeWithKeys(w, r, &in)
	if !ok {
		return
	}

	if in.Qty != nil && (*in.Qty < 1 || *in.Qty > maxQty) || in.Relief != nil && !slices.Contains(reliefValues, *in.Relief) {
		writeError(w, http.StatusUnprocessableEntity, "bad qty or relief")
		return
	}

	now := s.Now().UTC()
	if in.TakenAt != nil && in.TakenAt.After(now.Add(clockSkew)) {
		writeError(w, http.StatusUnprocessableEntity, "taken_at in the future")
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

		taken := or(in.TakenAt, cur.TakenAt).UTC()

		if err := q.UpdateIntake(ctx, db.UpdateIntakeParams{
			ID: id, UserID: uid, Qty: or(in.Qty, cur.Qty), Relief: relief,
			TakenAt: taken, LocalDate: diary.LocalDate(taken, loadLocation(cur.Tz)),
		}); err != nil {
			return err
		}

		if !taken.Equal(cur.TakenAt) {
			if err := moveIntake(ctx, q, cur, taken.Add(FollowupDelay), now); err != nil {
				return err
			}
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

// moveIntake — последствия правки времени приёма: ещё не заданный вопрос «помогло?» переносится на
// fire (или отменяется, если этот момент прошёл), дни приступа с неизвестным концом пересчитываются.
func moveIntake(ctx context.Context, q *db.Queries, i db.GetIntakeRow, fire, now time.Time) error {
	var err error
	if fire.After(now) {
		_, err = q.MoveIntakeFollowup(ctx, db.MoveIntakeFollowupParams{MedIntakeID: &i.ID, NextFireAt: fire})
	} else {
		err = q.DisableIntakeFollowup(ctx, &i.ID)
	}

	if err != nil || i.AttackID == nil {
		return err
	}

	return q.RefreshUnknownSpan(ctx, *i.AttackID)
}

func (s *Server) deleteIntake(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}

	ctx := r.Context()

	err := s.inTx(ctx, func(q *db.Queries) error {
		attackID, err := q.DeleteIntake(ctx, db.DeleteIntakeParams{ID: id, UserID: userID(ctx)})
		if err != nil || attackID == nil {
			return err
		}

		return q.RefreshUnknownSpan(ctx, *attackID)
	})
	if err != nil {
		s.fail(w, r, "delete intake", err)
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

		if journal.Over(a) {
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
