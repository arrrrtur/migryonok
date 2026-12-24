package bot

import (
	"net/url"

	"github.com/arrrrtur/migryonok/backend/internal/reminders"
)

const attackEndPrefix = "attack:end:"

// errSkip — напоминание неактуально (например, приступ уже закончился): не отправляем.
var errSkip = reminders.ErrNotRelevant

// screenURL — ссылка на Mini App с нужным экраном (?screen=quiet).
func (b *Bot) screenURL(screen string) string {
	u, err := url.Parse(b.webAppURL)
	if err != nil || b.webAppURL == "" {
		return ""
	}

	q := u.Query()
	q.Set("screen", screen)
	u.RawQuery = q.Encode()

	return u.String()
}
