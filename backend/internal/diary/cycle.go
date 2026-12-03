package diary

// Окно «около начала месячных»: от −2 до +3 дней, как у менструальной мигрени в ICHD-3.
const (
	CycleDaysBefore = 2
	CycleDaysAfter  = 3
)

// CycleShare — сколько приступов периода пришлось на окно около начала месячных.
// Это частота, а не диагноз.
type CycleShare struct {
	// InWindow — приступы в окне −2…+3 от какого-либо начала месячных.
	InWindow int `json:"in_window"`
	// Attacks — все приступы периода.
	Attacks int `json:"attacks"`
	// Starts — отметки, чьё окно задевает период; 0 — фронт просит отметить начало месячных.
	Starts int `json:"starts"`
}

// CycleSpan — отметки, которые нужно загрузить для периода [from, to]: окно отметки
// за 3 дня до from ещё задевает from, а за 2 дня после to — задевает to.
func CycleSpan(from, to Date) (spanFrom, spanTo Date) {
	return from.AddDate(0, 0, -CycleDaysAfter), to.AddDate(0, 0, CycleDaysBefore)
}

// InCycleWindow — попадает ли день в окно −2…+3 хотя бы одной отметки.
func InCycleWindow(day Date, starts []Date) bool {
	for _, s := range starts {
		if !day.Before(s.AddDate(0, 0, -CycleDaysBefore)) && !day.After(s.AddDate(0, 0, CycleDaysAfter)) {
			return true
		}
	}

	return false
}

// CycleAttacks считает приступы периода [from, to] в окне около начала месячных.
// attacks — даты приступов (по одной на приступ), starts — отметки начала месячных.
func CycleAttacks(attacks, starts []Date, from, to Date) CycleShare {
	var out CycleShare

	spanFrom, spanTo := CycleSpan(from, to)
	for _, s := range starts {
		if !s.Before(spanFrom) && !s.After(spanTo) {
			out.Starts++
		}
	}

	for _, a := range attacks {
		if a.Before(from) || a.After(to) {
			continue
		}

		out.Attacks++

		if InCycleWindow(a, starts) {
			out.InWindow++
		}
	}

	return out
}
