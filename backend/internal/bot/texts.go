package bot

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/diary"
	"github.com/arrrrtur/migryonok/backend/internal/reminders"
)

// Ответы на ежедневный вопрос.
const (
	answerNone = "none"
	answerPast = "past"
	answerNow  = "now"
	answerAsk  = "ask" // «Изменить ответ»: задать вопрос снова
	// Кнопки прежних версий: день с болью.
	answerMild   = "mild"
	answerStrong = "strong"

	checkinQuestion  = "Как голова сегодня?"
	checkinPainReply = "Записал день с болью."
	checkinErrReply  = "Не получилось записать ответ. Откройте дневник, чтобы отметить день."

	habitPrefix = "ctime:"
	habitKeep   = "keep"
	habitKept   = "Хорошо, оставлю как есть. Поменять время можно в настройках уведомлений."
)

// checkinData — callback «Как голова сегодня?»: ответ и дата, за которую задан вопрос.
func checkinData(answer string, day time.Time) string {
	return checkinPrefix + answer + ":" + day.Format(time.DateOnly)
}

// parseCheckin разбирает checkin:<answer>:<YYYY-MM-DD>.
func parseCheckin(data string) (answer string, day time.Time, ok bool) {
	parts := strings.Split(strings.TrimPrefix(data, checkinPrefix), ":")
	if len(parts) != 2 {
		return "", time.Time{}, false
	}

	switch parts[0] {
	case answerNone, answerPast, answerNow, answerAsk, answerMild, answerStrong:
	default:
		return "", time.Time{}, false
	}

	day, err := time.Parse(time.DateOnly, parts[1])

	return parts[0], day, err == nil
}

// parseIDData разбирает <prefix><id>:<value> (value может быть пустым).
func parseIDData(data, prefix string) (id int64, value string, ok bool) {
	rest := strings.TrimPrefix(data, prefix)
	idPart, value, _ := strings.Cut(rest, ":")

	id, err := strconv.ParseInt(idPart, 10, 64)

	return id, value, err == nil && id > 0
}

var reliefAnswers = map[string]string{"full": "Да, прошло", "partial": "Частично", "none": "Нет"}

// medTitle — «суматриптан 50 мг» для текста сообщения.
func medTitle(name, dose string) string { return strings.TrimSpace(strings.ToLower(name) + " " + dose) }

// followupText — «Вы приняли суматриптан 50 мг в 16:30. Помогло?»
func followupText(name, dose string, at time.Time) string {
	return fmt.Sprintf("Вы приняли %s в %s. Помогло?", medTitle(name, dose), at.Format("15:04"))
}

// doseEveText — накануне: «Завтра укол: эренумаб 140 мг. Прошло 27 дней с прошлого, 1 декабря.»
// today и last — локальные даты (полночь UTC).
func doseEveText(med string, last *time.Time, today time.Time) string {
	s := "Завтра укол: " + med + "."
	if last == nil || last.After(today) {
		return s
	}

	n := int(today.Sub(*last).Hours() / 24)

	verb := "Прошло"
	if n%10 == 1 && n%100 != 11 {
		verb = "Прошёл"
	}

	return fmt.Sprintf("%s %s %d %s с прошлого, %s.", s, verb, n, daysWord(n), dayMonth(*last))
}

// doseDayText — в день приёма: «Сегодня день укола: эренумаб 140 мг.»
func doseDayText(med string) string { return "Сегодня день укола: " + med + "." }

// doseTakenReply — после «Сделал(а)»: «Записал. Следующий укол — 26 января.»
// Если укол был раньше сегодняшнего дня, называем и его дату.
func doseTakenReply(day, today, next time.Time) string {
	if day.Equal(today) {
		return "Записал. Следующий укол — " + dayMonth(next) + "."
	}

	return "Записал укол " + dayMonth(day) + ". Следующий — " + dayMonth(next) + "."
}

const (
	doseTomorrowReply = "Хорошо, напомню завтра."
	doseEarlierPrompt = "Когда сделали укол?"
	doseGoneReply     = "Это напоминание уже выключено. Расписание можно поменять в аптечке."
	doseErrorReply    = "Не получилось записать. Отметьте укол в аптечке."
)

// doseAgo — подписи кнопок «Сделал(а) раньше»: сколько дней назад.
var doseAgo = [...]string{1: "Вчера", 2: "2 дня назад", 3: "3 дня назад"}

func reliefReply(relief, name string) string {
	switch relief {
	case "none":
		return fmt.Sprintf("Жаль. Отметил, что %s не помог. Можно записать в дневнике, что приняли ещё.", strings.ToLower(name))
	case "partial":
		return "Записал: «частично». Это попадёт в статистику «Что помогает»."
	default:
		return "Записал: помогло. Это попадёт в статистику «Что помогает»."
	}
}

// checkinFreeReply — ответ на «Не болела».
func checkinFreeReply(streak int) string {
	if streak > 1 {
		return fmt.Sprintf("Записал день без боли. Серия: %d %s 🌿", streak, daysWord(streak))
	}

	return "Записал день без боли 🌿"
}

// dayQuestion — вопрос о дне day, когда ответ меняют: это бывает и на следующий день.
func dayQuestion(day, today time.Time) string {
	if day.Equal(today) {
		return checkinQuestion
	}

	return "Как голова была " + dayMonth(day) + "?"
}

func habitQuestion(habit reminders.LocalTime) string {
	return fmt.Sprintf("Чаще всего вы отвечаете около %s. Перенести вопрос?", habit)
}

func habitMoved(lt reminders.LocalTime) string {
	return fmt.Sprintf("Готово, буду спрашивать в %s.", lt)
}

// weeklyText — итоги недели без оценок и советов.
func weeklyText(painDays int, avg *float64, pillDays int) string {
	if painDays == 0 {
		return fmt.Sprintf("Итоги недели: дней с болью — 0, дней с таблетками — %d.", pillDays)
	}

	a := "—"
	if avg != nil {
		a = strings.Replace(strconv.FormatFloat(*avg, 'f', 1, 64), ".", ",", 1)
	}

	return fmt.Sprintf("Итоги недели: дней с болью — %d, средняя сила — %s, дней с таблетками — %d.", painDays, a, pillDays)
}

func daysWord(n int) string {
	switch a, b := n%100, n%10; {
	case a > 10 && a < 20:
		return "дней"
	case b == 1:
		return "день"
	case b > 1 && b < 5:
		return "дня"
	default:
		return "дней"
	}
}

// visitPrepText — «Через 3 дня приём у врача: 15 декабря, 11:00. …» (at — в зоне приёма).
func visitPrepText(at time.Time) string {
	return fmt.Sprintf("Через 3 дня приём у врача: %s, %s. Соберите отчёт и пройдите MIDAS, если давно не проходили.",
		dayMonth(at), at.Format("15:04"))
}

// Ответы на вопрос о пропущенных днях.
const (
	missedNone    = "none"
	missedPain    = "pain"
	missedUnknown = "idk"
)

// missedData — callback «мы не виделись N дней»: ответ и границы пропущенных дней.
func missedData(answer string, from, to time.Time) string {
	return missedPrefix + answer + ":" + from.Format(time.DateOnly) + ":" + to.Format(time.DateOnly)
}

// parseMissed разбирает missed:<answer>:<from>:<to>.
func parseMissed(data string) (answer string, from, to time.Time, ok bool) {
	parts := strings.Split(strings.TrimPrefix(data, missedPrefix), ":")
	if len(parts) != 3 {
		return "", from, to, false
	}

	switch parts[0] {
	case missedNone, missedPain, missedUnknown:
	default:
		return "", from, to, false
	}

	from, err1 := time.Parse(time.DateOnly, parts[1])
	to, err2 := time.Parse(time.DateOnly, parts[2])

	return parts[0], from, to, err1 == nil && err2 == nil && !to.Before(from)
}

var monthsGen = [...]string{
	"января", "февраля", "марта", "апреля", "мая", "июня",
	"июля", "августа", "сентября", "октября", "ноября", "декабря",
}

// dayMonth — «28 ноября».
func dayMonth(d time.Time) string {
	return fmt.Sprintf("%d %s", d.Day(), monthsGen[d.Month()-1])
}

// missedText — «Кажется, мы не виделись 4 дня: 28 ноября – 1 декабря. Голова в эти дни болела?»
func missedText(from, to time.Time) string {
	n := diary.DaysBetween(from, to)

	return fmt.Sprintf("Кажется, мы не виделись %d %s: %s – %s. Голова в эти дни болела?",
		n, daysWord(n), dayMonth(from), dayMonth(to))
}

func missedButton(answer string, n int) string {
	switch answer {
	case missedNone:
		if n == 2 {
			return "Оба дня без боли"
		}

		return fmt.Sprintf("Все %d %s без боли", n, daysWord(n))
	case missedPain:
		return "Болела, отмечу в календаре"
	default:
		return "Не помню"
	}
}

func missedReply(answer string, n int) string {
	switch answer {
	case missedNone:
		return fmt.Sprintf("Записал %d %s. А как сегодня?", n, calmDaysWord(n))
	case missedPain:
		return "Откройте календарь и нажмите на дни, когда болело. А как сегодня?"
	default:
		return "Ничего страшного, оставлю эти дни без отметок. А как сегодня?"
	}
}

// calmDaysWord — «спокойный день / спокойных дня / спокойных дней».
func calmDaysWord(n int) string {
	if daysWord(n) == "день" {
		return "спокойный день"
	}

	return "спокойных " + daysWord(n)
}

// Вопросы о сне и стрессе после «Не болела».
const (
	factorSleep   = "sleep"
	factorStress  = "stress"
	factorOffData = factorPrefix + "off"
	sleepQuestion = "Ещё 5 секунд, если хотите: сколько спали прошлой ночью?"
)

var sleepAnswers = map[diary.SleepBucket]string{
	diary.SleepShort: "Меньше 6 ч", diary.SleepNormal: "6–8 ч", diary.SleepLong: "Больше 8 ч",
}

// stressAnswers — кнопка и значение day_logs.stress (0–3, 0 — «нет», в чек-ине не спрашиваем).
var stressAnswers = map[string]struct {
	text  string
	level int16
}{
	"low": {"Низкий", 1}, "mid": {"Средний", 2}, "high": {"Высокий", 3},
}

var stressOrder = []string{"low", "mid", "high"}

// factorData — callback factor:<kind>:<value>:<YYYY-MM-DD>.
func factorData(kind, value string, day time.Time) string {
	return factorPrefix + kind + ":" + value + ":" + day.Format(time.DateOnly)
}

// parseFactor разбирает factor:<kind>:<value>:<YYYY-MM-DD>, проверяя значение.
func parseFactor(data string) (kind, value string, day time.Time, ok bool) {
	parts := strings.Split(strings.TrimPrefix(data, factorPrefix), ":")
	if len(parts) != 3 {
		return "", "", day, false
	}

	kind, value = parts[0], parts[1]

	switch kind {
	case factorSleep:
		_, ok = diary.SleepBucket(value).Hours()
	case factorStress:
		_, ok = stressAnswers[value]
	}

	day, err := time.Parse(time.DateOnly, parts[2])

	return kind, value, day, ok && err == nil
}
