package bot

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Запись приступа в чате: «🤕 Болит» → сила → лекарство → через 2 часа «прошло?».
const (
	painPrefix    = "pain:"
	painMedPrefix = "pmed:"
	checkPrefix   = "achk:"

	painButton    = "🤕 Болит"
	painSameData  = painPrefix + "same"
	checkEnd      = "end"
	checkStill    = "still"
	painAskText   = "Сочувствую. Какая сила сейчас?"
	painSameReply = "Понял, он уже записан. Если свет мешает, в дневнике есть тихий режим."
	painNoUser    = "Откройте дневник один раз, чтобы я узнал ваш часовой пояс. После этого приступ можно будет записать прямо здесь."
	painErrReply  = "Не получилось записать. Попробуйте ещё раз или запишите приступ в дневнике."
	painNoMed     = "Без лекарства"

	// attackCheckDelay — через сколько бот спрашивает «прошло?».
	attackCheckDelay = 2 * time.Hour
	// attackCheckMaxAge — старше этого приступа бот больше не переспрашивает.
	attackCheckMaxAge = 8 * time.Hour
	// reliefWindow — приём не раньше этого срока до «Прошло» считается помогшим.
	reliefWindow = 3 * time.Hour
	// ongoingWindow — идущий приступ младше этого срока: «Болит» спрашивает, тот же ли он.
	ongoingWindow = 24 * time.Hour
	// maxMedButtons — сколько лекарств аптечки показать кнопками.
	maxMedButtons = 6
)

// isPainText — сообщение «Болит» с кнопки или набранное руками: без учёта регистра и эмодзи.
func isPainText(s string) bool {
	s = strings.TrimFunc(s, func(r rune) bool { return !unicode.IsLetter(r) })

	return strings.EqualFold(s, "болит")
}

// painData — callback выбора силы: pain:<n>:<unix начала приступа>.
func painData(n int, started time.Time) string {
	return painPrefix + strconv.Itoa(n) + ":" + strconv.FormatInt(started.Unix(), 10)
}

// parsePain разбирает pain:<n>:<unix>; n — от 1 до 10.
func parsePain(data string) (n int16, started time.Time, ok bool) {
	nPart, tsPart, found := strings.Cut(strings.TrimPrefix(data, painPrefix), ":")
	if !found {
		return 0, started, false
	}

	n64, err1 := strconv.ParseInt(nPart, 10, 16)
	n = int16(n64)
	ts, err2 := strconv.ParseInt(tsPart, 10, 64)

	if err1 != nil || err2 != nil || n < 1 || n > 10 || ts <= 0 {
		return 0, started, false
	}

	return n, time.Unix(ts, 0).UTC(), true
}

// painMedData — callback выбора лекарства: pmed:<attack>:<medication>, 0 — без лекарства.
func painMedData(attackID, medID int64) string {
	return painMedPrefix + itoa(attackID) + ":" + itoa(medID)
}

// parsePainMed разбирает pmed:<attack>:<medication>.
func parsePainMed(data string) (attackID, medID int64, ok bool) {
	a, m, found := strings.Cut(strings.TrimPrefix(data, painMedPrefix), ":")
	if !found {
		return 0, 0, false
	}

	attackID, err1 := strconv.ParseInt(a, 10, 64)
	medID, err2 := strconv.ParseInt(m, 10, 64)

	return attackID, medID, err1 == nil && err2 == nil && attackID > 0 && medID >= 0
}

// checkData — callback ответа на «прошло?»: achk:<end|still>:<attack>.
func checkData(answer string, attackID int64) string {
	return checkPrefix + answer + ":" + itoa(attackID)
}

// parseCheck разбирает achk:<end|still>:<attack>.
func parseCheck(data string) (answer string, attackID int64, ok bool) {
	answer, idPart, found := strings.Cut(strings.TrimPrefix(data, checkPrefix), ":")
	if !found || answer != checkEnd && answer != checkStill {
		return "", 0, false
	}

	attackID, err := strconv.ParseInt(idPart, 10, 64)

	return answer, attackID, err == nil && attackID > 0
}

// painRecorded — «Записал приступ с 14:20, сила 7. Приняли что-нибудь?» (started — в зоне пользователя).
func painRecorded(started time.Time, n int) string {
	return fmt.Sprintf("Записал приступ с %s, сила %d. Приняли что-нибудь?", started.Format("15:04"), n)
}

// painOngoing — «Приступ с 14:20 (сила 7) ещё идёт. Это он же или новый?»
func painOngoing(started time.Time, n int) string {
	return fmt.Sprintf("Приступ с %s (сила %d) ещё идёт. Это он же или новый?", started.Format("15:04"), n)
}

// painMedReply — ответ после выбора лекарства; name пустое — без лекарства.
func painMedReply(name string, at time.Time) string {
	const tail = " Отдыхайте. Через 2 часа спрошу, прошло ли."
	if name == "" {
		return "Хорошо." + tail
	}

	return fmt.Sprintf("Отметил: %s в %s.%s", strings.ToLower(name), at.Format("15:04"), tail)
}

// checkText — «Прошло 2 часа. Как голова?»: часы от начала приступа, не меньше одного.
func checkText(elapsed time.Duration) string {
	h := max(int((elapsed + 30*time.Minute).Hours()), 1)

	return fmt.Sprintf("%s %d %s. Как голова?", passedWord(h), h, hoursWord(h))
}

// checkEndReply — «Ура! Отметил конец приступа в 16:21, он длился 2 ч.» (end — в зоне пользователя).
func checkEndReply(end time.Time, lasted time.Duration) string {
	return fmt.Sprintf("Ура! Отметил конец приступа в %s, он длился %s.", end.Format("15:04"), durationShort(lasted))
}

const (
	checkStillReply = "Понимаю. Спрошу ещё раз через 2 часа. Если свет мешает, в дневнике есть тихий режим."
	checkLongReply  = "Понимаю. Больше не буду переспрашивать: когда пройдёт, отметьте конец приступа в дневнике. " +
		"Если свет мешает, там есть тихий режим."
	checkGoneReply = "Этот приступ уже закрыт или удалён."
)

// checkinPainDay — честный ответ на «Не болит», если за день уже записан приступ.
func checkinPainDay(started time.Time, n int) string {
	return fmt.Sprintf("За этот день уже записан приступ с %s, сила %d, поэтому день остаётся днём с болью. "+
		"Если запись ошибочная, её можно удалить в дневнике.", started.Format("15:04"), n)
}

// durationShort — «2 ч», «45 мин», «2 ч 15 мин»; от часа — с точностью до 5 минут.
func durationShort(d time.Duration) string {
	step := time.Minute
	if d >= time.Hour {
		step = 5 * time.Minute
	}

	m := max(int(d.Round(step).Minutes()), 1)

	switch h, mm := m/60, m%60; {
	case h == 0:
		return fmt.Sprintf("%d мин", mm)
	case mm == 0:
		return fmt.Sprintf("%d ч", h)
	default:
		return fmt.Sprintf("%d ч %d мин", h, mm)
	}
}

func hoursWord(n int) string {
	switch a, b := n%100, n%10; {
	case a > 10 && a < 20:
		return "часов"
	case b == 1:
		return "час"
	case b > 1 && b < 5:
		return "часа"
	default:
		return "часов"
	}
}

// passedWord — «Прошёл 1 час», «Прошло 2 часа».
func passedWord(n int) string {
	if hoursWord(n) == "час" {
		return "Прошёл"
	}

	return "Прошло"
}

// painSummary — вопрос о лекарстве после ответа: «Записал приступ с 14:20, сила 7. Лекарство: суматриптан.»
func painSummary(started time.Time, n int, med string) string {
	s := fmt.Sprintf("Записал приступ с %s, сила %d.", started.Format("15:04"), n)
	if med == "" {
		return s + " Без лекарства."
	}

	return s + " Лекарство: " + strings.ToLower(med) + "."
}
