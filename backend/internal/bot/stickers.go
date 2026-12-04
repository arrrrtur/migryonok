package bot

import (
	"bytes"
	"context"
	"embed"
	"sync"

	tgbot "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// Стикеры тигрёнка по настроению: состояния маскота из mascot/moods, WEBP 512×512.
const (
	moodMedium = "medium"
	moodPill   = "pill"
	moodSleep  = "sleep"
	moodNoPain = "no_pain"
)

//go:embed stickers/*.webp
var stickerFiles embed.FS

// stickerCache — file_id уже загруженных стикеров: файл отправляется один раз за жизнь процесса.
type stickerCache struct {
	mu  sync.Mutex
	ids map[string]string
}

func (c *stickerCache) get(mood string) string {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.ids[mood]
}

func (c *stickerCache) set(mood, id string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.ids == nil {
		c.ids = map[string]string{}
	}

	c.ids[mood] = id
}

// sendSticker присылает тигрёнка в настроении mood. Ошибки не фатальны: текст важнее картинки.
func (b *Bot) sendSticker(ctx context.Context, chatID int64, mood string) {
	var file models.InputFile

	if id := b.stickers.get(mood); id != "" {
		file = &models.InputFileString{Data: id}
	} else {
		data, err := stickerFiles.ReadFile("stickers/" + mood + ".webp")
		if err != nil {
			b.log.Error("sticker file", "mood", mood, "err", err)
			return
		}

		file = &models.InputFileUpload{Filename: mood + ".webp", Data: bytes.NewReader(data)}
	}

	msg, err := b.api.SendSticker(ctx, &tgbot.SendStickerParams{ChatID: chatID, Sticker: file})
	if err != nil {
		b.log.Warn("send sticker", "mood", mood, "err", err)
		return
	}

	if msg != nil && msg.Sticker != nil {
		b.stickers.set(mood, msg.Sticker.FileID)
	}
}
