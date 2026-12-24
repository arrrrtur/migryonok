package bot

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Запись приступа в чате: «🤕 Болит» → сила → лекарство, дальше живёт карточка приступа (card.go).
const (
	painPrefix    = "pain:"
	painMedPrefix = "pmed:"
	checkPrefix   = "achk:"

	painButton      = "🤕 Болит"
	painSameData    = painPrefix + "same"
	painAskText     = "Сочувствую. Какая сила сейчас?"
	painSameReply   = "Понял, он уже записан. Если свет мешает, в дневнике есть тихий режим."
	painNoUser      = "Откройте дневник один раз, чтобы я узнал ваш часовой пояс. После этого приступ можно будет записать прямо здесь."
	painErrReply    = "Не получилось записать. Попробуйте ещё раз или запишите приступ в дневнике."
	painOngoingLead = "Этот приступ уже записан."
	painNoMed       = "Без лекарства"

	// attackCheckDelay — через сколько бот спрашивает «прошло?».
	attackCheckDelay = 2 * time.Hour
	// attackCheckMaxAge — старше этого приступа бот больше не переспрашивает.
	attackCheckMaxAge = 8 * time.Hour
	// reliefWindow — о приёме не раньше этого срока до конца приступа карточка спрашивает «помогло?».
	reliefWindow = 3 * time.Hour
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

// checkText — «Прошло 2 часа. Как голова?»: часы от начала приступа, не меньше одного.
func checkText(elapsed time.Duration) string {
	h := max(int((elapsed + 30*time.Minute).Hours()), 1)

	return fmt.Sprintf("%s %d %s. Как голова?", passedWord(h), h, hoursWord(h))
}

const checkGoneReply = "Этот приступ уже удалён."

// checkinPainDay — честный ответ на «Не болела», если за день уже записан приступ.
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
