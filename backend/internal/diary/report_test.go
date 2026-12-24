package diary

import (
	"testing"
)

func TestComputeReport(t *testing.T) {
	full := "full"
	in := StatsInput{
		Today: date("2026-11-29"), First: date("2026-10-15"),
		Attacks: []StatAttack{
			{Date: date("2026-10-20"), Last: date("2026-10-21"), Intensity: 8, Triggers: []string{"Недосып"}},
			{Date: date("2026-11-05"), Last: date("2026-11-05"), Intensity: 4},
		},
		Intakes: []StatIntake{
			{Date: date("2026-10-20"), Medication: "Суматриптан", Kind: MedKindTriptan, Relief: &full},
			{Date: date("2026-10-20"), Medication: "Суматриптан", Kind: MedKindTriptan},
			{Date: date("2026-11-05"), Medication: "Магний", Kind: MedKindPreventive},
		},
		Logs: []DayLog{{Date: date("2026-11-06")}, {Date: date("2026-11-07"), HadHeadache: true}},
	}

	r, err := ComputeReport(in, "3m")
	if err != nil {
		t.Fatal(err)
	}

	// Дневнику 46 дней: период начинается с его первого дня, среднее делится на полтора месяца.
	if r.From != "2026-10-15" || r.Days != 45 || r.Filled != 5 || r.PainDays != 4 || r.MedDays != 1 || r.Attacks != 2 {
		t.Errorf("итоги: %+v", r)
	}

	if r.PainDaysPerMonth == nil || *r.PainDaysPerMonth != 2.7 || r.AvgIntensity == nil || *r.AvgIntensity != 6.7 {
		t.Errorf("средние: %v %v", r.PainDaysPerMonth, r.AvgIntensity)
	}

	if len(r.Calendar) != 46 || r.Calendar[5].State != DayPainful || *r.Calendar[5].Intensity != 8 || r.Calendar[0].State != DayUnknown {
		t.Errorf("полоса: %d дней, %+v", len(r.Calendar), r.Calendar[5])
	}

	if d := r.Calendar[22]; d.Date != "2026-11-06" || d.State != DayFree || r.Calendar[23].State != DayPainful || r.Calendar[23].Intensity != nil {
		t.Errorf("ответы чек-ина: %+v %+v", d, r.Calendar[23])
	}

	if len(r.Months) != 2 || r.Months[0] != (ReportMonth{Month: "2026-10", PainDays: 2, MedDays: 1}) || r.Months[1].PainDays != 2 {
		t.Errorf("месяцы: %+v", r.Months)
	}

	if len(r.Medicines) != 1 || r.Medicines[0] != (ReportMed{Medication: "Суматриптан", Days: 1, Intakes: 2, Helped: 1, Answered: 1}) {
		t.Errorf("лекарства без профилактики: %+v", r.Medicines)
	}

	// Дневнику две недели: среднего на месяц нет.
	in.First = in.Today.AddDate(0, 0, -13)
	in.Attacks = in.Attacks[:0]

	if r, _ = ComputeReport(in, "1y"); r.PainDaysPerMonth != nil || len(r.Calendar) != 14 {
		t.Errorf("две недели: %v, %d дней", r.PainDaysPerMonth, len(r.Calendar))
	}

	if _, err := ComputeReport(in, "2w"); err == nil {
		t.Error("неизвестный период")
	}
}

func TestPillLimit(t *testing.T) {
	if PillLimit(true) != 10 || PillLimit(false) != 15 {
		t.Error("порог 10 с триптанами и комбинированными, иначе 15")
	}
}
