package bot

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Ответы на ежедневный вопрос.
const (
	answerNone   = "none"
	answerMild   = "mild"
	answerStrong = "strong"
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
	case answerNone, answerMild, answerStrong:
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

// followupText — «Вы приняли суматриптан 50 мг в 16:30. Помогло?»
func followupText(name, dose string, at time.Time) string {
	med := strings.TrimSpace(strings.ToLower(name) + " " + dose)
	return fmt.Sprintf("Вы приняли %s в %s. Помогло?", med, at.Format("15:04"))
}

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

func checkinReply(answer string, streak int) string {
	switch answer {
	case answerNone:
		if streak > 1 {
			return fmt.Sprintf("Отлично! Серия без боли: %d %s 🌿", streak, daysWord(streak))
		}

		return "Отлично, отметил спокойный день 🌿"
	case answerStrong:
		return "Сочувствую. Записал. Если свет мешает, откройте тихий режим, а детали можно добавить позже."
	default:
		return "Записал. Если захочется, добавьте детали в дневнике."
	}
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

var monthsGen = [...]string{"января", "февраля", "марта", "апреля", "мая", "июня", "июля", "августа", "сентября", "октября", "ноября", "декабря"}

// visitPrepText — «Через 3 дня приём у врача: 15 декабря, 11:00. …» (at — в зоне приёма).
func visitPrepText(at time.Time) string {
	return fmt.Sprintf("Через 3 дня приём у врача: %d %s, %s. Соберите отчёт и пройдите MIDAS, если давно не проходили.",
		at.Day(), monthsGen[at.Month()-1], at.Format("15:04"))
}
