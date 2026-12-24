package httpapi

import (
	"context"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// courseJSON — карточка «было — стало» курса профилактики в «Динамике».
type courseJSON struct {
	MedicationID int64   `json:"medication_id"`
	Medication   string  `json:"medication"`
	StartedOn    string  `json:"started_on"`
	EndedOn      *string `json:"ended_on"`
	diary.CourseEffect
}

// statsJSON — ответ GET /stats: статистика периода и курсы профилактики (не зависят от периода).
type statsJSON struct {
	diary.Stats
	Courses []courseJSON `json:"courses"`
}

// courses считает «было — стало» для неархивных курсов профилактики, на которых прошёл месяц.
func courses(ctx context.Context, q *db.Queries, userID int64, today, first time.Time) ([]courseJSON, error) {
	meds, err := q.ListCourses(ctx, userID)
	if err != nil || len(meds) == 0 {
		return []courseJSON{}, err
	}

	from := today
	for _, m := range meds {
		if f := diary.CourseDataFrom(*m.CourseStartedOn); f.Before(from) {
			from = f
		}
	}

	d, err := loadDays(ctx, q, userID, from, today, today)
	if err != nil {
		return nil, err
	}

	pain := d.PainByDay()
	out := []courseJSON{}

	for _, m := range meds {
		e, ok := diary.ComputeCourseEffect(pain, diary.Course{Started: *m.CourseStartedOn, Ended: m.CourseEndedOn}, today, first)
		if !ok {
			continue
		}

		name := m.Name
		if m.DefaultDose != "" {
			name += " " + m.DefaultDose
		}

		out = append(out, courseJSON{
			MedicationID: m.ID, Medication: name, StartedOn: m.CourseStartedOn.Format(time.DateOnly),
			EndedOn: formatDate(m.CourseEndedOn), CourseEffect: e,
		})
	}

	return out, nil
}
