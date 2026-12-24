package httpapi

import (
	"net/http"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

type meResponse struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	Tz        string `json:"tz"`
	Onboarded bool   `json:"onboarded"`
	// DeviceTz отличается от Tz — фронт спрашивает «Похоже, вы в другом
	// часовом поясе. Присылать напоминания по местному времени?».
	DeviceTz   string `json:"device_tz,omitempty"`
	TzMismatch bool   `json:"tz_mismatch"`
	// WriteAccess — бот может писать: разрешение есть и бот не заблокирован.
	WriteAccess bool `json:"write_access"`
	// TrackCycle — включено отслеживание цикла (по умолчанию выключено).
	TrackCycle bool `json:"track_cycle"`
	// ConsentNeeded — согласия с текущим текстом о хранении данных ещё нет.
	ConsentNeeded bool `json:"consent_needed"`
}

// consentVersion — версия текста согласия и политики в приложении (POLICY_VERSION в webapp). Растёт,
// когда меняется смысл текста: приложение спросит согласие снова.
const consentVersion = 1

func validConsent(v int16) bool { return v >= 1 && v <= consentVersion }

func toMe(u db.User, deviceTZ string) meResponse {
	return meResponse{
		ID:          u.ID,
		FirstName:   u.FirstName,
		Tz:          u.Tz,
		Onboarded:   u.Onboarded,
		DeviceTz:    deviceTZ,
		TzMismatch:  deviceTZ != "" && deviceTZ != u.Tz,
		WriteAccess: u.WriteAccess && u.BotBlockedAt == nil,
		TrackCycle:  u.TrackCycle,

		ConsentNeeded: u.ConsentVersion == nil || *u.ConsentVersion < consentVersion,
	}
}

// validTZ возвращает зону, если это корректное IANA-имя.
func validTZ(name string) (string, bool) {
	if name == "" || name == "Local" {
		return "", false
	}

	if _, err := time.LoadLocation(name); err != nil {
		return "", false
	}

	return name, true
}

// getMe вызывается при каждом открытии Mini App: создаёт или обновляет
// пользователя. Новому пользователю таймзона берётся с устройства.
func (s *Server) getMe(w http.ResponseWriter, r *http.Request) {
	data := InitData(r.Context())
	tg := data.User
	deviceTZ, ok := validTZ(r.Header.Get(TimezoneHeader))

	initialTZ := deviceTZ
	if !ok {
		initialTZ = "UTC"
	}

	locale := tg.LanguageCode
	if locale == "" {
		locale = "ru"
	}

	var username *string
	if tg.Username != "" {
		username = &tg.Username
	}

	q := db.New(s.Pool)

	u, err := q.UpsertUser(r.Context(), db.UpsertUserParams{
		ID:        tg.ID,
		FirstName: tg.FirstName,
		Username:  username,
		Locale:    locale,
		Tz:        initialTZ,
	})
	if err != nil {
		s.fail(w, r, "upsert user", err)
		return
	}

	// Telegram сообщает в initData, что пользователь уже разрешил боту писать. Блокировку бота это не
	// отменяет: её снимают разблокировка, сообщение боту или requestWriteAccess.
	if tg.AllowsWrite && !u.WriteAccess && u.BotBlockedAt == nil {
		if err := q.SetUserWriteAccess(r.Context(), db.SetUserWriteAccessParams{ID: u.ID, WriteAccess: true}); err != nil {
			s.fail(w, r, "write access", err)
			return
		}

		u.WriteAccess = true
	}

	writeJSON(w, http.StatusOK, toMe(u, deviceTZ))
}

// patchMe сохраняет результат requestWriteAccess и настройку «Отслеживать цикл».
func (s *Server) patchMe(w http.ResponseWriter, r *http.Request) {
	var body struct {
		WriteAccess *bool `json:"write_access"`
		TrackCycle  *bool `json:"track_cycle"`
	}
	if !decode(w, r, &body) {
		return
	}

	ctx := r.Context()
	q := db.New(s.Pool)

	if body.WriteAccess != nil {
		if err := q.SetUserWriteAccess(ctx, db.SetUserWriteAccessParams{ID: userID(ctx), WriteAccess: *body.WriteAccess}); err != nil {
			s.fail(w, r, "write access", err)
			return
		}
	}

	if body.TrackCycle != nil {
		if err := q.SetUserTrackCycle(ctx, db.SetUserTrackCycleParams{ID: userID(ctx), TrackCycle: *body.TrackCycle}); err != nil {
			s.fail(w, r, "track cycle", err)
			return
		}
	}

	u, err := q.GetUser(ctx, userID(ctx))
	if err != nil {
		s.fail(w, r, "get user", err)
		return
	}

	deviceTZ, _ := validTZ(r.Header.Get(TimezoneHeader))
	writeJSON(w, http.StatusOK, toMe(u, deviceTZ))
}

// putConsent сохраняет согласие с показанной версией текста.
func (s *Server) putConsent(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version int16 `json:"version"`
	}
	if !decode(w, r, &body) {
		return
	}

	if !validConsent(body.Version) {
		writeError(w, http.StatusUnprocessableEntity, badConsent)
		return
	}

	ctx := r.Context()
	q := db.New(s.Pool)

	err := q.SetUserConsent(ctx, db.SetUserConsentParams{ID: userID(ctx), Version: body.Version, At: s.Now()})
	if err != nil {
		s.fail(w, r, "consent", err)
		return
	}

	u, err := q.GetUser(ctx, userID(ctx))
	if err != nil {
		s.fail(w, r, "get user", err)
		return
	}

	deviceTZ, _ := validTZ(r.Header.Get(TimezoneHeader))
	writeJSON(w, http.StatusOK, toMe(u, deviceTZ))
}

const badConsent = "unknown consent version"

// deleteMe удаляет пользователя и все его данные (каскадом в БД).
func (s *Server) deleteMe(w http.ResponseWriter, r *http.Request) {
	if err := db.New(s.Pool).DeleteUser(r.Context(), userID(r.Context())); err != nil {
		s.fail(w, r, "delete user", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// putTimezone меняет таймзону пользователя и пересчитывает next_fire_at
// всех его регулярных напоминаний: локальное время «на часах» сохраняется.
func (s *Server) putTimezone(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tz string `json:"tz"`
	}
	if !decode(w, r, &body) {
		return
	}

	tz, ok := validTZ(body.Tz)
	if !ok {
		writeError(w, http.StatusUnprocessableEntity, "unknown timezone")
		return
	}

	ctx := r.Context()

	err := s.inTx(ctx, func(q *db.Queries) error {
		return setTimezone(ctx, q, userID(ctx), tz, s.Now())
	})
	if err != nil {
		s.fail(w, r, "set timezone", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
