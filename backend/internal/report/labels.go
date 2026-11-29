package report

// Подписи для отчёта — те же, что в Mini App (webapp/src/i18n/ru.ts).
var (
	ZoneNames = map[string]string{
		"crown": "темя", "fore_c": "лоб по центру", "fore_l": "лоб слева", "fore_r": "лоб справа",
		"bridge": "переносица", "eye_l": "левый глаз", "eye_r": "правый глаз",
		"temple_l": "левый висок", "temple_r": "правый висок", "par_l": "теменная слева", "par_r": "теменная справа",
		"occ_l": "затылок слева", "occ_r": "затылок справа", "neck_l": "основание черепа слева",
		"neck_r": "основание черепа справа", "ear_l": "около левого уха", "ear_r": "около правого уха",
		"face_l": "скула и челюсть слева", "face_r": "скула и челюсть справа",
	}
	CharacterNames = map[string]string{
		"pulsating": "пульсирующая", "pressing": "давящая", "squeezing": "сжимающая", "stabbing": "колющая", "dull": "тупая",
	}
	ReliefNames = map[string]string{"full": "помог", "partial": "частично", "none": "не помог"}
	monthsNom   = [...]string{"Январь", "Февраль", "Март", "Апрель", "Май", "Июнь", "Июль", "Август", "Сентябрь", "Октябрь", "Ноябрь", "Декабрь"}
)

// MonthName — «Ноябрь 2026».
func MonthName(month, year int) string { return monthsNom[month-1] + " " + itoa(year) }
