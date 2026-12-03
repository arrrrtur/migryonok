package diary

import (
	"errors"
	"testing"
)

func TestMIDASScore(t *testing.T) {
	tests := []struct {
		name    string
		answers []int
		want    int
		wantErr bool
	}{
		{"сумма", []int{2, 3, 1, 4, 0}, 10, false},
		{"все нули", []int{0, 0, 0, 0, 0}, 0, false},
		{"максимум", []int{92, 92, 92, 92, 92}, 460, false},
		{"мало ответов", []int{1, 2, 3, 4}, 0, true},
		{"много ответов", []int{1, 2, 3, 4, 5, 6}, 0, true},
		{"отрицательный", []int{1, -1, 0, 0, 0}, 0, true},
		{"больше 92", []int{93, 0, 0, 0, 0}, 0, true},
		{"пусто", nil, 0, true},
	}
	for _, tt := range tests {
		got, err := MIDASScore(tt.answers)
		if tt.wantErr {
			if !errors.Is(err, ErrInvalid) {
				t.Errorf("%s: want ErrInvalid, got %v", tt.name, err)
			}

			continue
		}

		if err != nil || got != tt.want {
			t.Errorf("%s: got %d, %v, want %d", tt.name, got, err, tt.want)
		}
	}
}

func TestMIDASDue(t *testing.T) {
	ptr := func(s string) *Date { d := date(s); return &d }

	tests := []struct {
		name  string
		last  *Date
		today string
		want  bool
	}{
		{"нет результатов", nil, "2026-12-03", true},
		{"вчера", ptr("2026-12-02"), "2026-12-03", false},
		{"89 дней", ptr("2026-09-05"), "2026-12-03", false},
		{"ровно 90 дней", ptr("2026-09-04"), "2026-12-03", true},
		{"95 дней", ptr("2026-08-30"), "2026-12-03", true},
	}
	for _, tt := range tests {
		if got := MIDASDue(tt.last, date(tt.today)); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}
