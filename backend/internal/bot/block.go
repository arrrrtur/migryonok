package bot

import (
	"context"
	"time"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// blockChange — что обновление говорит о блокировке бота: пользователь заблокировал его (blocked)
// или снова пишет, нажимает кнопки, разблокировал. ok = false — ничего не говорит.
func blockChange(u *models.Update) (userID int64, blocked, ok bool) {
	switch {
	case u.MyChatMember != nil:
		if u.MyChatMember.Chat.Type != models.ChatTypePrivate {
			return 0, false, false
		}

		return u.MyChatMember.From.ID, u.MyChatMember.NewChatMember.Type == models.ChatMemberTypeBanned, true
	case u.Message != nil && u.Message.From != nil && u.Message.Chat.Type == models.ChatTypePrivate:
		return u.Message.From.ID, false, true
	case u.CallbackQuery != nil:
		return u.CallbackQuery.From.ID, false, true
	default:
		return 0, false, false
	}
}

// trackBlock отмечает блокировку бота и снимает отметку, когда пользователь вернулся. Настройки
// напоминаний не меняются: после возврата они приходят как раньше.
func (b *Bot) trackBlock(next tgbot.HandlerFunc) tgbot.HandlerFunc {
	return func(ctx context.Context, api *tgbot.Bot, u *models.Update) {
		if id, blocked, ok := blockChange(u); ok {
			b.setBlocked(ctx, id, blocked)
		}

		next(ctx, api, u)
	}
}

func (b *Bot) setBlocked(ctx context.Context, userID int64, blocked bool) {
	q := db.New(b.pool)

	var err error
	if blocked {
		err = q.SetBotBlocked(ctx, db.SetBotBlockedParams{ID: userID, BlockedAt: time.Now().UTC()})
	} else {
		_, err = q.ClearBotBlocked(ctx, userID)
	}

	if err != nil {
		b.log.Warn("bot block", "blocked", blocked, "err", err)
	}
}
