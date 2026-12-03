// Package diary — правила дневника без ввода-вывода: проверка полей приступа, длительность,
// подсчёт дней с болью и таблетками, серии и статистика. Все даты — локальные даты пользователя.
package diary

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// ZoneIDs — 25 зон головы; _l — левая сторона пациента. Порядок совпадает с webapp
// (src/i18n/ru.ts): новые зоны только добавляются в конец.
var ZoneIDs = []string{
	"crown", "fore_c", "fore_l", "fore_r", "bridge", "eye_l", "eye_r", "temple_l", "temple_r",
	"par_l", "par_r", "occ_l", "occ_r", "neck_l", "neck_r", "ear_l", "ear_r", "face_l", "face_r",
	"behind_ear_l", "behind_ear_r", "jaw_l", "jaw_r", "nape_l", "nape_r",
}

// Уровни зоны.
const (
	ZoneHurts     = 1
	ZoneEpicenter = 2
)

// Zone — отмеченная зона головы.
type Zone struct {
	ID    string `json:"id"`
	Level int    `json:"level"`
}

// Допустимые значения перечислений.
var (
	DurationBuckets = []string{"lt1h", "1to4h", "4to72h", "all_day", "ongoing"}
	SidePatterns    = []string{"always_same", "alternates", "switched"}
	Radiates        = []string{"eye", "neck", "teeth"}
	Characters      = []string{"pulsating", "pressing", "squeezing", "stabbing", "dull"}
	// Symptoms: последние четыре — тревожные признаки («красные флаги»). Новые обычные симптомы
	// добавляются перед ними.
	Symptoms = []string{
		"nausea", "photophobia", "phonophobia", "aura", "vomiting", "worse_on_activity",
		"thunderclap", "fever", "weakness", "speech",
	}
	// Impacts — как боль мешала делам: делал(а) всё, с трудом, не мог(ла).
	Impacts       = []string{"normal", "reduced", "bedridden"}
	AuraTypes     = []string{"visual", "sensory", "speech"}
	AuraDurations = []string{"lt5m", "5to60m", "gt60m"}
	AuraTimings   = []string{"before", "during", "without"}
)

// SymptomAura — симптом, к которому относятся подробности ауры.
const SymptomAura = "aura"

// HasAura — отмечена ли аура; без неё подробности ауры не хранятся.
func HasAura(symptoms []string) bool {
	return slices.Contains(symptoms, SymptomAura)
}

// ErrInvalid — значение поля приступа не прошло проверку.
var ErrInvalid = errors.New("invalid")

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// ValidateIntensity проверяет силу боли 0–10.
func ValidateIntensity(v int) error {
	if v < 0 || v > 10 {
		return invalid("intensity %d out of 0..10", v)
	}

	return nil
}

// ValidateZones проверяет id, уровни, повторы и что эпицентр не больше одного.
func ValidateZones(zones []Zone) error {
	seen := map[string]bool{}
	epicenters := 0

	for _, z := range zones {
		if !slices.Contains(ZoneIDs, z.ID) {
			return invalid("unknown zone %q", z.ID)
		}

		if seen[z.ID] {
			return invalid("duplicate zone %q", z.ID)
		}

		seen[z.ID] = true

		switch z.Level {
		case ZoneHurts:
		case ZoneEpicenter:
			epicenters++
		default:
			return invalid("zone %q level %d", z.ID, z.Level)
		}
	}

	if epicenters > 1 {
		return invalid("more than one epicenter")
	}

	return nil
}

// ValidateEnum проверяет, что значение входит в список (nil — поле не задано).
func ValidateEnum(field string, v *string, allowed []string) error {
	if v != nil && !slices.Contains(allowed, *v) {
		return invalid("%s %q", field, *v)
	}

	return nil
}

// ValidateSet проверяет элементы множества и отсутствие повторов.
func ValidateSet(field string, vs, allowed []string) error {
	seen := map[string]bool{}

	for _, v := range vs {
		if !slices.Contains(allowed, v) || seen[v] {
			return invalid("%s %q", field, v)
		}

		seen[v] = true
	}

	return nil
}

// bucketLength — верхняя граница чипа длительности.
var bucketLength = map[string]time.Duration{
	"lt1h":    time.Hour,
	"1to4h":   4 * time.Hour,
	"4to72h":  72 * time.Hour,
	"all_day": 24 * time.Hour,
}

// EndFor возвращает ended_at для чипа длительности: started + верхняя граница; для
// «Идёт сейчас» и пустого чипа — nil (приступ идёт).
func EndFor(bucket *string, started time.Time) *time.Time {
	if bucket == nil {
		return nil
	}

	d, ok := bucketLength[*bucket]
	if !ok {
		return nil
	}

	end := started.Add(d)

	return &end
}

// LocalDate — дата момента t по часам в зоне loc (как дата без зоны, полночь UTC).
func LocalDate(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// IntensityPoint — изменение силы боли (тихий режим, редактирование).
type IntensityPoint struct {
	At        time.Time `json:"at"`
	Intensity int       `json:"intensity"`
}
