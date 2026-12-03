package diary

import "time"

// MIDAS — опросник влияния головной боли на жизнь (Migraine Disability Assessment):
// 5 вопросов о днях за последние 3 месяца. Балл — сумма ответов. Степени тяжести
// приложение не показывает: это не диагноз.
const (
	MIDASQuestions = 5
	// MIDASMaxDays — больше дней в 3 месяцах не бывает.
	MIDASMaxDays = 92
	// MIDASRepeatDays — через сколько дней предлагать пройти опросник снова.
	MIDASRepeatDays = 90
)

// MIDASScore проверяет ответы и возвращает балл.
func MIDASScore(answers []int) (int, error) {
	if len(answers) != MIDASQuestions {
		return 0, invalid("midas: need %d answers, got %d", MIDASQuestions, len(answers))
	}

	score := 0

	for i, a := range answers {
		if a < 0 || a > MIDASMaxDays {
			return 0, invalid("midas: answer %d must be 0..%d", i+1, MIDASMaxDays)
		}

		score += a
	}

	return score, nil
}

// MIDASDue сообщает, пора ли предложить опросник: результатов нет или последнему
// MIDASRepeatDays дней и больше. Даты — локальные (local_date).
func MIDASDue(last *Date, today Date) bool {
	if last == nil {
		return true
	}

	return today.Sub(*last) >= MIDASRepeatDays*24*time.Hour
}
