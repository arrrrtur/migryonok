package report

// Подписи для отчёта — те же, что в Mini App (webapp/src/i18n/ru.ts).
var (
	ZoneNames = map[string]string{
		"crown": "темя", "fore_c": "лоб по центру", "fore_l": "лоб слева", "fore_r": "лоб справа",
		"bridge": "переносица", "eye_l": "вокруг левого глаза", "eye_r": "вокруг правого глаза",
		"temple_l": "левый висок", "temple_r": "правый висок", "par_l": "теменная слева", "par_r": "теменная справа",
		"occ_l": "затылок слева", "occ_r": "затылок справа", "neck_l": "основание черепа слева",
		"neck_r": "основание черепа справа", "ear_l": "перед левым ухом", "ear_r": "перед правым ухом",
		"face_l": "скула слева", "face_r": "скула справа",
		"behind_ear_l": "за левым ухом", "behind_ear_r": "за правым ухом",
		"jaw_l": "челюсть слева", "jaw_r": "челюсть справа", "nape_l": "шея сзади слева", "nape_r": "шея сзади справа",
	}
	CharacterNames = map[string]string{
		"pulsating": "пульсирующая", "pressing": "давящая", "squeezing": "сжимающая", "stabbing": "колющая", "dull": "тупая",
	}
	SymptomNames = map[string]string{
		"nausea": "тошнота", "vomiting": "рвота", "photophobia": "свет раздражает", "phonophobia": "звук раздражает",
		"worse_on_activity": "хуже от движения", "aura": "аура", "thunderclap": "внезапная сильнейшая боль",
		"fever": "температура", "weakness": "слабость в руке или ноге", "speech": "нарушение речи",
	}
	ImpactNames = map[string]string{"normal": "делам не мешала", "reduced": "дела с трудом", "bedridden": "пришлось лежать"}
	ReliefNames = map[string]string{"full": "помог", "partial": "частично", "none": "не помог"}
	monthsNom   = [...]string{"Январь", "Февраль", "Март", "Апрель", "Май", "Июнь", "Июль", "Август", "Сентябрь", "Октябрь", "Ноябрь", "Декабрь"}
)

// MonthName — «Ноябрь 2026».
func MonthName(month, year int) string { return monthsNom[month-1] + " " + itoa(year) }
