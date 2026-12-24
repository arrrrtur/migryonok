package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/journal"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// readingInput — тело POST /attacks/{id}/readings.
type readingInput struct {
	Intensity *int16 `json:"intensity"`
	// At — момент замера, по умолчанию сейчас.
	At *time.Time `json:"at"`
	// ClientID — UUID замера на клиенте: повтор запроса не создаёт второй замер.
	ClientID *string `json:"client_id"`
}

func (in readingInput) validate(now time.Time) error {
	if in.Intensity == nil {
		return errors.New("intensity is required")
	}

	if err := diary.ValidateIntensity(int(*in.Intensity)); err != nil {
		return err
	}

	if in.At != nil && in.At.After(now.Add(clockSkew)) {
		return errors.New("at is in the future")
	}

	if in.ClientID != nil {
		_, err := parseClientID(*in.ClientID)
		return err
	}

	return nil
}

// postReading записывает силу боли в приступе и возвращает приступ.
func (s *Server) postReading(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}

	var in readingInput
	if !decode(w, r, &in) {
		return
	}

	now := s.Now().UTC()
	if err := in.validate(now); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	ctx := r.Context()
	uid := userID(ctx)
	clientID, _ := parseClientID(or(in.ClientID, "")) // формат проверен в validate

	var a db.Attack

	err := s.inTx(ctx, func(q *db.Queries) error {
		if err := q.LockUser(ctx, uid); err != nil {
			return err
		}

		cur, err := q.GetAttack(ctx, db.GetAttackParams{ID: id, UserID: uid})
		if err != nil {
			return err
		}

		err = journal.Measure(ctx, q, cur, or(in.At, now).UTC(), *in.Intensity, clientID)
		if errors.Is(err, journal.ErrOutsideAttack) {
			return badInput{"reading outside the attack"}
		}

		if err != nil {
			return err
		}

		a, err = q.GetAttack(ctx, db.GetAttackParams{ID: id, UserID: uid})

		return err
	})
	if s.badOrFail(w, r, "create reading", err) {
		return
	}

	s.writeAttack(w, r, db.New(s.Pool), a, http.StatusCreated)
}
