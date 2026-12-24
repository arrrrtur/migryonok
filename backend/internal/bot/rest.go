package bot

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/jackc/pgx/v5"

	"github.com/arrrrtur/migryonok/backend/internal/journal"
	"github.com/arrrrtur/migryonok/backend/internal/reminders"
	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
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

// restCheck — «Прошёл час. Как вы?» после «Лягу полежать» в тихом режиме.
func (b *Bot) restCheck(ctx context.Context, r db.Reminder, p *tgbot.SendMessageParams) error {
	if r.AttackID == nil {
		return errSkip
	}

	a, err := db.New(b.pool).GetAttack(ctx, db.GetAttackParams{ID: *r.AttackID, UserID: r.UserID})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && journal.Over(a) {
		return errSkip
	}

	if err != nil {
		return err
	}

	p.Text = "Прошёл час. Как вы?"
	row := []models.InlineKeyboardButton{{Text: "Прошло", CallbackData: attackEndPrefix + itoa(a.ID)}}

	if link := b.screenURL("quiet"); link != "" {
		row = append(row, models.InlineKeyboardButton{Text: "Ещё болит", WebApp: &models.WebAppInfo{URL: link}})
	}

	p.ReplyMarkup = &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{row}}

	return nil
}

// onAttackEnd закрывает приступ кнопкой «Прошло» из чата.
func (b *Bot) onAttackEnd(ctx context.Context, api *tgbot.Bot, u *models.Update) {
	cq := u.CallbackQuery

	id, err := strconv.ParseInt(strings.TrimPrefix(cq.Data, attackEndPrefix), 10, 64)
	if err != nil {
		return
	}

	text := "Отметил, что приступ закончился. Берегите себя 🌿"

	q := db.New(b.pool)

	a, err := q.GetAttack(ctx, db.GetAttackParams{ID: id, UserID: cq.From.ID})
	if err == nil {
		_, err = journal.Finish(ctx, q, a, time.Now().UTC())
	}

	if err != nil {
		b.log.Error("end attack", "err", err)

		text = "Не получилось сохранить. Отметьте конец приступа в дневнике."
	}

	_, _ = api.AnswerCallbackQuery(ctx, &tgbot.AnswerCallbackQueryParams{CallbackQueryID: cq.ID})
	b.editOrSend(ctx, cq, text, nil)
}
