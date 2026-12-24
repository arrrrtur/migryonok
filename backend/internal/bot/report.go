package bot

import (
	"bytes"
	"context"
	"errors"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"github.com/arrrrtur/migryonok/backend/internal/httpapi"
	"github.com/arrrrtur/migryonok/backend/internal/report"
)

// SendFiles реализует httpapi.ReportSender: присылает файлы документами одним сообщением.
func (b *Bot) SendFiles(ctx context.Context, chatID int64, files []report.File, caption string) error {
	var err error

	if len(files) == 1 {
		_, err = b.api.SendDocument(ctx, &tgbot.SendDocumentParams{
			ChatID:   chatID,
			Document: &models.InputFileUpload{Filename: files[0].Name, Data: bytes.NewReader(files[0].Data)},
			Caption:  caption,
		})
	} else {
		_, err = b.api.SendMediaGroup(ctx, &tgbot.SendMediaGroupParams{ChatID: chatID, Media: mediaGroup(files, caption)})
	}

	if errors.Is(err, tgbot.ErrorForbidden) {
		return httpapi.ErrBotBlocked
	}

	return err
}

// mediaGroup — документы одной группы; подпись под последним: Telegram показывает её под всей группой.
func mediaGroup(files []report.File, caption string) []models.InputMedia {
	media := make([]models.InputMedia, len(files))

	for i, f := range files {
		doc := &models.InputMediaDocument{Media: "attach://" + f.Name, MediaAttachment: bytes.NewReader(f.Data)}
		if i == len(files)-1 {
			doc.Caption = caption
		}

		media[i] = doc
	}

	return media
}

// SendAlert пишет владельцу сервиса о сбое или запуске.
func (b *Bot) SendAlert(ctx context.Context, chatID int64, text string) error {
	_, err := b.api.SendMessage(ctx, &tgbot.SendMessageParams{ChatID: chatID, Text: text})
	return err
}
