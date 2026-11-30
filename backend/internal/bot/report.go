package bot

import (
	"bytes"
	"context"
	"errors"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/arrrrtur/migryonok/backend/internal/httpapi"
)

// SendReport реализует httpapi.ReportSender: присылает PDF документом в чат.
func (b *Bot) SendReport(ctx context.Context, chatID int64, filename string, pdf []byte, caption string) error {
	_, err := b.api.SendDocument(ctx, &tgbot.SendDocumentParams{
		ChatID:   chatID,
		Document: &models.InputFileUpload{Filename: filename, Data: bytes.NewReader(pdf)},
		Caption:  caption,
	})
	if errors.Is(err, tgbot.ErrorForbidden) {
		return httpapi.ErrBotBlocked
	}

	return err
}
