// Package httpapi — REST API для Mini App.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Server struct {
	Pool        *pgxpool.Pool
	Log         *slog.Logger
	BotToken    string
	InitDataTTL time.Duration
	CORSOrigins []string
	// BotWebhook — обработчик webhook бота, если бот работает не через long polling.
	BotWebhook http.Handler
	// LinkSecret — секрет ссылок врачу; пусто — ключ выводится из токена бота.
	LinkSecret string
	// Reports отправляет отчёт и таблицы в чат (бот).
	Reports ReportSender
	// PublicURL — публичный адрес сервиса (WEBAPP_URL) для ссылок врачу; пусто — только путь.
	PublicURL string
	Now       func() time.Time
	// Alert сообщает владельцу об ошибке приложения; nil — только журнал.
	Alert func(what string)

	reportLimit cooldown
	tablesLimit cooldown
	exportLimit cooldown
}

func (s *Server) Router() http.Handler {
	if s.Now == nil {
		s.Now = time.Now
	}

	r := chi.NewRouter()
	r.Use(middleware.RequestID, s.recoverer, middleware.Timeout(requestTimeout))
	r.Use(cors(s.CORSOrigins))

	r.Get("/healthz", s.healthz)

	if s.BotWebhook != nil {
		r.Handle("/telegram/webhook", s.BotWebhook)
	}

	// Страница врача по ссылке: без initData, доступ только по токену (не под /api).
	r.Route("/d/{token}", func(r chi.Router) {
		r.Use(publicHeaders, s.limit(newLimiter(guestRate, guestBurst), byAddr))
		r.Get("/", s.doctorPage)
		r.Get("/pdf", s.doctorPDF)
	})

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(Auth(s.BotToken, s.InitDataTTL, s.Now), s.limit(newLimiter(userRate, userBurst), byUser))
		r.Get("/me", s.getMe)
		r.Patch("/me", s.patchMe)
		r.Delete("/me", s.deleteMe)
		r.Put("/me/timezone", s.putTimezone)
		r.Put("/me/consent", s.putConsent)
		r.Post("/onboarding", s.postOnboarding)
		r.Post("/export", s.postExport)

		r.Get("/medications", s.listMedications)
		r.Post("/medications", s.postMedication)
		r.Patch("/medications/{id}", s.patchMedication)
		r.Put("/medications/{id}/reminder", s.putMedicationReminder)

		r.Get("/triggers", s.listTriggers)
		r.Post("/triggers", s.postTrigger)

		r.Get("/today", s.getToday)
		r.Get("/calendar", s.getCalendar)
		r.Get("/insights", s.getInsights)
		r.Get("/stats", s.getStats) // для приложений, открытых до появления /insights
		r.Get("/report", s.getReport)
		r.Post("/reports/pdf", s.postReport)
		r.Post("/reports/csv", s.postReportCSV)

		r.Get("/midas", s.getMidas)
		r.Post("/midas", s.postMidas)
		r.Get("/visit", s.getVisit)
		r.Put("/visit", s.putVisit)
		r.Delete("/visit", s.deleteVisit)
		r.Post("/visit/questions", s.postQuestion)
		r.Delete("/visit/questions", s.deleteDoneQuestions)
		r.Patch("/visit/questions/{id}", s.patchQuestion)
		r.Delete("/visit/questions/{id}", s.deleteQuestion)
		r.Get("/doctor-link", s.getDoctorLink)
		r.Post("/doctor-link", s.postDoctorLink)
		r.Delete("/doctor-link", s.deleteDoctorLink)
		r.Put("/cycle/starts/{date}", s.putCycleStart)
		r.Delete("/cycle/starts/{date}", s.deleteCycleStart)
		r.Put("/days/{date}/pain-free", s.putPainFree)
		r.Delete("/days/{date}/pain-free", s.deletePainFree)

		r.Post("/client-errors", s.postClientError)

		r.Get("/reminders", s.getReminders)
		r.Patch("/reminders", s.patchReminders)

		r.Get("/attacks", s.listAttacks)
		r.Post("/attacks", s.postAttack)
		r.Get("/attacks/{id}", s.getAttack)
		r.Patch("/attacks/{id}", s.patchAttack)
		r.Delete("/attacks/{id}", s.deleteAttack)
		r.Post("/attacks/{id}/intakes", s.postIntake)
		r.Post("/attacks/{id}/readings", s.postReading)
		r.Post("/attacks/{id}/rest", s.postRest)
		r.Post("/intakes", s.postLooseIntake)
		r.Patch("/intakes/{id}", s.patchIntake)
		r.Delete("/intakes/{id}", s.deleteIntake)
	})

	return r
}

const (
	// requestTimeout — предел на запрос вместе с базой; дольше всех собирается и отправляется PDF.
	requestTimeout = 50 * time.Second
	// healthTimeout — сколько ждать базу при проверке снаружи.
	healthTimeout = 3 * time.Second
)

// healthz отвечает 204, если сервис и база работают. По нему сервис проверяют снаружи.
func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
	defer cancel()

	if err := s.Pool.Ping(ctx); err != nil {
		s.Log.WarnContext(ctx, "healthz: database", "err", err)
		writeError(w, http.StatusServiceUnavailable, "database is unavailable")

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// recoverer превращает панику обработчика в ответ 500 и запись в журнале, о которой узнает владелец.
func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() { //nolint:contextcheck // контекст запроса взят из r
			v := recover()
			if v == nil {
				return
			}

			if err, ok := v.(error); ok && errors.Is(err, http.ErrAbortHandler) {
				panic(v) // так обработчик прерывает ответ намеренно
			}

			s.Log.ErrorContext(r.Context(), "panic in http handler", "panic", v, "stack", string(debug.Stack()))
			writeError(w, http.StatusInternalServerError, "internal error")
		}()

		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// cors нужен только для локальной разработки, когда фронт на другом порту.
// В проде Mini App и API лучше отдавать с одного домена.
func cors(origins []string) func(http.Handler) http.Handler {
	allowed := make(map[string]bool, len(origins))
	for _, o := range origins {
		allowed[o] = true
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if o := r.Header.Get("Origin"); o != "" && allowed[o] {
				w.Header().Set("Access-Control-Allow-Origin", o)
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, "+TimezoneHeader)
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")

				if r.Method == http.MethodOptions {
					w.WriteHeader(http.StatusNoContent)
					return
				}
			}

			next.ServeHTTP(w, r)
		})
	}
}
