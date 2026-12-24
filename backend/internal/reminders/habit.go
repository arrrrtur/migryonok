package reminders

import (
	"slices"
	"time"
)

// Answer — ответ на вечерний вопрос: день вопроса (полночь UTC, как date из БД) и момент ответа.
type Answer struct {
	Day time.Time
	At  time.Time
}

const (
	minAnswers  = 5
	habitShift  = 30             // минут: меньшая разница не повод спрашивать
	habitRound  = 10             // минут
	habitLatest = 23*60 + 30     // позже 23:30 вопрос рискует уйти на следующий день
	habitNight  = (24 + 3) * 60  // ответ после трёх ночи — это уже ответ «с утра за вчера»
	dayMinutes  = 24 * 60        // минут в сутках
	hoursPerDay = 24 * time.Hour // длина суток в UTC
)

// HabitTime — когда человек обычно отвечает, если это заметно позже вопроса asked. Время считается от
// полуночи дня вопроса, чтобы ответы после полуночи не превращались в ранние.
func HabitTime(answers []Answer, asked LocalTime, loc *time.Location) (LocalTime, bool) {
	question := asked.Hour*60 + asked.Minute

	var minutes []int

	for _, a := range answers {
		at := a.At.In(loc)
		date := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC)
		m := int(date.Sub(a.Day)/hoursPerDay)*dayMinutes + at.Hour()*60 + at.Minute()

		// Раньше вопроса отвечают на карточку по команде /today: к времени вопроса это не относится.
		if m >= question && m <= habitNight {
			minutes = append(minutes, m)
		}
	}

	if len(minutes) < minAnswers {
		return LocalTime{}, false
	}

	slices.Sort(minutes)

	m := min((minutes[len(minutes)/2]+habitRound/2)/habitRound*habitRound, habitLatest)
	if m-question < habitShift {
		return LocalTime{}, false
	}

	return LocalTime{Hour: m / 60, Minute: m % 60}, true
}
