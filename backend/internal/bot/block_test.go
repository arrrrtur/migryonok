package bot

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"testing"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

func TestBlockChange(t *testing.T) {
	private := models.Chat{ID: 7, Type: models.ChatTypePrivate}
	group := models.Chat{ID: -7, Type: models.ChatTypeSupergroup}
	member := func(chat models.Chat, s models.ChatMemberType) *models.Update {
		return &models.Update{MyChatMember: &models.ChatMemberUpdated{
			Chat: chat, From: models.User{ID: 7}, NewChatMember: models.ChatMember{Type: s},
		}}
	}

	tests := []struct {
		name        string
		u           *models.Update
		blocked, ok bool
	}{
		{"заблокировал", member(private, models.ChatMemberTypeBanned), true, true},
		{"разблокировал", member(private, models.ChatMemberTypeMember), false, true},
		{"убрал бота из группы", member(group, models.ChatMemberTypeBanned), false, false},
		{"написал", &models.Update{Message: &models.Message{Chat: private, From: &models.User{ID: 7}}}, false, true},
		{"написал в группе", &models.Update{Message: &models.Message{Chat: group, From: &models.User{ID: 7}}}, false, false},
		{"нажал кнопку", &models.Update{CallbackQuery: &models.CallbackQuery{From: models.User{ID: 7}}}, false, true},
		{"другое", &models.Update{}, false, false},
	}
	for _, tt := range tests {
		id, blocked, ok := blockChange(tt.u)
		if blocked != tt.blocked || ok != tt.ok || ok && id != 7 {
			t.Errorf("%s: %d %v %v", tt.name, id, blocked, ok)
		}
	}
}

func TestMaybeDelivered(t *testing.T) {
	wrap := func(err error) error {
		return fmt.Errorf("error do request: %w", &url.Error{Op: "Post", URL: "https://example.org", Err: err})
	}

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"таймаут ответа", wrap(context.DeadlineExceeded), true},
		{"обрыв", wrap(errors.New("EOF")), true},
		{"нет соединения", wrap(&net.OpError{Op: "dial", Err: errors.New("refused")}), false},
		{"ответ Telegram", fmt.Errorf("%w, chat not found", tgbot.ErrorBadRequest), false},
		{"лимит", &tgbot.TooManyRequestsError{RetryAfter: 3}, false},
	}
	for _, tt := range tests {
		if got := maybeDelivered(tt.err); got != tt.want {
			t.Errorf("%s: %v", tt.name, got)
		}
	}
}
