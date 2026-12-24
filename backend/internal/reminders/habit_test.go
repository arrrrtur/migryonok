package reminders

import (
	"testing"
	"time"
)

func TestHabitTime(t *testing.T) {
	msk, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}

	// answers — ответы в эти минуты от полуночи дня вопроса, по московским часам.
	answers := func(minutes ...int) []Answer {
		out := make([]Answer, len(minutes))

		for i, m := range minutes {
			day := time.Date(2026, 12, 1+i, 0, 0, 0, 0, time.UTC)
			out[i] = Answer{Day: day, At: time.Date(2026, 12, 1+i, 0, m, 0, 0, msk).UTC()}
		}

		return out
	}
	at := func(h, m int) int { return h*60 + m }

	tests := []struct {
		name    string
		answers []Answer
		asked   LocalTime
		want    string
	}{
		{"отвечает на сорок минут позже", answers(at(21, 38), at(21, 41), at(21, 44), at(21, 35), at(21, 2), at(22, 50)), LocalTime{21, 0}, "21:40"},
		{"отвечает почти сразу", answers(at(21, 5), at(21, 1), at(21, 20), at(21, 3), at(21, 24)), LocalTime{21, 0}, ""},
		{"мало ответов", answers(at(22, 0), at(22, 0), at(22, 0), at(22, 0)), LocalTime{21, 0}, ""},
		{"после полуночи", answers(at(24, 20), at(24, 15), at(24, 30), at(23, 50), at(24, 40)), LocalTime{22, 30}, "23:30"},
		{"после полуночи, вопрос и так поздний", answers(at(24, 20), at(24, 15), at(24, 30), at(23, 50), at(24, 40)), LocalTime{23, 10}, ""},
		{"утренние ответы не в счёт", answers(at(33, 0), at(33, 0), at(33, 0), at(21, 1), at(21, 2)), LocalTime{21, 0}, ""},
		{"отметки днём по команде не в счёт", answers(at(12, 0), at(13, 0), at(22, 0), at(22, 0), at(22, 0)), LocalTime{21, 0}, ""},
	}
	for _, tt := range tests {
		got, ok := HabitTime(tt.answers, tt.asked, msk)
		if ok != (tt.want != "") || ok && got.String() != tt.want {
			t.Errorf("%s: %v %v, want %q", tt.name, got, ok, tt.want)
		}
	}
}
