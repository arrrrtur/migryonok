package bot

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-telegram/bot/models"

	"github.com/arrrrtur/migryonok/backend/internal/journal"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// Карточка приступа: одно сообщение, которое меняется на месте.
const (
	cardPrefix = "card:"

	actLess   = "less"
	actSame   = "same"
	actMore   = "more"
	actMeds   = "meds"
	actMed    = "med" // card:med:<приступ>:<лекарство>, 0 — без лекарства
	actEnd    = "end"
	actEndAt  = "endat" // card:endat:<приступ>:<минут назад>
	actBack   = "back"
	actRelief = "help" // card:help:<приступ>:<приём>:<ответ>

	cardErrReply = "Не получилось записать. Попробуйте ещё раз"
)

// cardMode — что спрашивает карточка идущего приступа.
type cardMode int

const (
	cardLive cardMode = iota
	cardMeds
	cardEnd
)

// endLabels — варианты «Когда прошло?», минут назад.
var (
	endLabels  = map[int]string{0: "Сейчас", 30: "30 минут назад", 60: "Час назад", 180: "3 часа назад"}
	endChoices = []int{0, 30, 60, 180}
)

// card — приступ и всё, что о нём показывает карточка.
type card struct {
	attack  db.Attack
	level   int16 // последний замер
	intakes []db.ListIntakesByAttacksRow
	meds    []db.Medication
	now     time.Time
	loc     *time.Location
}

type cardTap struct {
	action   string
	attackID int64
	arg      int64
	value    string
}

func cardButton(text, action string, attackID int64, args ...int64) models.InlineKeyboardButton {
	parts := []string{action, itoa(attackID)}
	for _, a := range args {
		parts = append(parts, itoa(a))
	}

	return models.InlineKeyboardButton{Text: text, CallbackData: cardPrefix + strings.Join(parts, ":")}
}

// reliefRow — ответы «помогло?» о приёме в карточке приступа.
func reliefRow(attackID, intakeID int64) []models.InlineKeyboardButton {
	var row []models.InlineKeyboardButton

	for _, v := range []string{"full", "partial", "none"} {
		b := cardButton(reliefAnswers[v], actRelief, attackID, intakeID)
		b.CallbackData += ":" + v
		row = append(row, b)
	}

	return row
}

// parseCard разбирает card:<действие>:<приступ>[:<аргумент>[:<ответ>]].
func parseCard(data string) (t cardTap, ok bool) {
	parts := strings.Split(strings.TrimPrefix(data, cardPrefix), ":")
	if len(parts) < 2 {
		return t, false
	}

	t.action = parts[0]

	want := 2

	switch t.action {
	case actLess, actSame, actMore, actMeds, actEnd, actBack:
	case actMed, actEndAt:
		want = 3
	case actRelief:
		want = 4
	default:
		return t, false
	}

	if len(parts) != want {
		return t, false
	}

	var err error
	if t.attackID, err = strconv.ParseInt(parts[1], 10, 64); err != nil || t.attackID <= 0 {
		return t, false
	}

	if want > 2 {
		if t.arg, err = strconv.ParseInt(parts[2], 10, 64); err != nil || t.arg < 0 {
			return t, false
		}
	}

	if t.action == actEndAt && endLabels[int(t.arg)] == "" {
		return t, false
	}

	if want > 3 {
		t.value = parts[3]
		_, ok = reliefAnswers[t.value]

		return t, ok
	}

	return t, true
}

// parseOldCard разбирает кнопки прежних версий: pmed:<приступ>:<лекарство>, achk:<end|still>:<приступ>,
// attack:end:<приступ>.
func parseOldCard(data string) (t cardTap, ok bool) {
	switch {
	case strings.HasPrefix(data, painMedPrefix):
		return parseCard(cardPrefix + actMed + ":" + strings.TrimPrefix(data, painMedPrefix))
	case strings.HasPrefix(data, checkPrefix+"still:"):
		return parseCard(cardPrefix + actSame + ":" + strings.TrimPrefix(data, checkPrefix+"still:"))
	case strings.HasPrefix(data, checkPrefix+"end:"):
		return parseCard(cardPrefix + actEnd + ":" + strings.TrimPrefix(data, checkPrefix+"end:"))
	case strings.HasPrefix(data, attackEndPrefix):
		return parseCard(cardPrefix + actEnd + ":" + strings.TrimPrefix(data, attackEndPrefix))
	default:
		return t, false
	}
}

// endOptions — варианты «Когда прошло?»: только позже последней отметки, что болит.
func (c card) endOptions() []int {
	out := []int{0}

	for _, m := range endChoices[1:] {
		if c.now.Add(-time.Duration(m) * time.Minute).After(journal.Seen(c.attack)) {
			out = append(out, m)
		}
	}

	return out
}

// askable — о приёме стоит спросить «помогло?»: ответа нет, принят не раньше чем за reliefWindow до конца.
func askable(i db.ListIntakesByAttacksRow, end time.Time) bool {
	return i.Relief == nil && i.MedicationKind != medPreventive && end.Sub(i.TakenAt) <= reliefWindow
}

// unanswered — приём закончившегося приступа, о котором карточка спрашивает «помогло?».
func (c card) unanswered() (db.ListIntakesByAttacksRow, bool) {
	if c.attack.EndedAt == nil || c.attack.EndUnknown {
		return db.ListIntakesByAttacksRow{}, false
	}

	for _, i := range c.intakes {
		if askable(i, *c.attack.EndedAt) {
			return i, true
		}
	}

	return db.ListIntakesByAttacksRow{}, false
}

func (c card) text(mode cardMode) string {
	if journal.Over(c.attack) {
		return c.summary()
	}

	lines := []string{
		fmt.Sprintf("Болит %s, сейчас %d", durationShort(c.now.Sub(c.attack.StartedAt)), c.level),
		fmt.Sprintf("Началось %s, максимум %d", c.at(c.attack.StartedAt), c.attack.Intensity),
	}
	lines = append(lines, c.intakeLines()...)

	switch mode {
	case cardMeds:
		lines = append(lines, "", "Что приняли?")
	case cardEnd:
		lines = append(lines, "", "Когда прошло?")
	case cardLive:
		if seen := journal.Seen(c.attack); seen.Sub(c.attack.StartedAt) >= time.Minute {
			lines = append(lines, "Последняя отметка "+c.at(seen))
		}
	}

	return strings.Join(lines, "\n")
}

// summary — итог закончившегося приступа.
func (c card) summary() string {
	a := c.attack

	var lines []string
	if a.EndedAt == nil || a.EndUnknown {
		lines = []string{fmt.Sprintf("Приступ начался %s, максимум %d", c.at(a.StartedAt), a.Intensity), "Когда он закончился, неизвестно"}
	} else {
		lines = []string{
			"Приступ закончился 🌿",
			fmt.Sprintf("%s – %s, %s, максимум %d", strings.TrimPrefix(c.at(a.StartedAt), "в "), c.endAt(*a.EndedAt), durationShort(a.EndedAt.Sub(a.StartedAt)), a.Intensity),
		}
	}

	lines = append(lines, c.intakeLines()...)
	if i, ok := c.unanswered(); ok {
		lines = append(lines, "", "Помогло ли лекарство: "+medTitle(i.MedicationName, i.Dose)+"?")
	}

	return strings.Join(lines, "\n")
}

var reliefWords = map[string]string{"full": "помогло", "partial": "помогло частично", "none": "не помогло"}

func (c card) intakeLines() []string {
	out := make([]string, 0, len(c.intakes))

	for _, i := range c.intakes {
		s := "💊 " + strings.TrimSpace(i.MedicationName+" "+i.Dose)
		if i.Qty > 1 {
			s += fmt.Sprintf(" ×%d", i.Qty)
		}

		s += " " + c.at(i.TakenAt)
		if i.Relief != nil {
			s += ", " + reliefWords[*i.Relief]
		}

		out = append(out, s)
	}

	return out
}

// at — «в 14:20», а если это другой день — «28 ноября в 14:20».
func (c card) at(t time.Time) string {
	t = t.In(c.loc)
	if t.Format(time.DateOnly) == c.now.In(c.loc).Format(time.DateOnly) {
		return "в " + t.Format("15:04")
	}

	return dayMonth(t) + " в " + t.Format("15:04")
}

// endAt — время конца; дата нужна, если приступ закончился не в день начала.
func (c card) endAt(end time.Time) string {
	end = end.In(c.loc)
	if end.Format(time.DateOnly) == c.attack.StartedAt.In(c.loc).Format(time.DateOnly) {
		return end.Format("15:04")
	}

	return dayMonth(end) + " в " + end.Format("15:04")
}

func withLead(lead, text string) string {
	if lead == "" {
		return text
	}

	return lead + "\n\n" + text
}

func measuredNote(level int16) string { return fmt.Sprintf("Записано: сейчас %d", level) }

func takenNote(name string, at time.Time) string {
	return fmt.Sprintf("Записано: %s в %s", strings.ToLower(name), at.Format("15:04"))
}
