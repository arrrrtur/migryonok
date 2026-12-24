// Package config читает настройки из переменных окружения.
package config

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	BotToken    string        // BOT_TOKEN — токен от @BotFather
	DatabaseURL string        // DATABASE_URL — postgres://...
	HTTPAddr    string        // HTTP_ADDR — адрес API, по умолчанию :8080
	WebAppURL   string        // WEBAPP_URL — публичный HTTPS-адрес Mini App
	CORSOrigins []string      // CORS_ORIGINS — через запятую, для локальной разработки
	InitDataTTL time.Duration // INITDATA_TTL — срок жизни initData, по умолчанию 24h
	// BotWebhookURL — если задан, бот работает через webhook, иначе long polling.
	BotWebhookURL    string // BOT_WEBHOOK_URL
	BotWebhookSecret string // BOT_WEBHOOK_SECRET
	LinkSecret       string // LINK_SECRET — секрет ссылок врачу; пусто — ключ из токена бота
	AlertChatID      int64  // ALERT_CHAT_ID — кому бот пишет о сбоях; 0 — никому, только журнал
	Version          string // APP_VERSION — версия для сообщений о запуске
}

func Load() (Config, error) {
	c := Config{
		BotToken:         os.Getenv("BOT_TOKEN"),
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		HTTPAddr:         envOr("HTTP_ADDR", ":8080"),
		WebAppURL:        os.Getenv("WEBAPP_URL"),
		BotWebhookURL:    os.Getenv("BOT_WEBHOOK_URL"),
		BotWebhookSecret: os.Getenv("BOT_WEBHOOK_SECRET"),
		LinkSecret:       os.Getenv("LINK_SECRET"),
		InitDataTTL:      24 * time.Hour,
		Version:          envOr("APP_VERSION", "dev"),
	}
	if v := os.Getenv("CORS_ORIGINS"); v != "" {
		for o := range strings.SplitSeq(v, ",") {
			if o = strings.TrimSpace(o); o != "" {
				c.CORSOrigins = append(c.CORSOrigins, o)
			}
		}
	}

	if v := os.Getenv("INITDATA_TTL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return c, errors.New("config: INITDATA_TTL must be a Go duration, e.g. 24h")
		}

		c.InitDataTTL = d
	}

	if v := os.Getenv("ALERT_CHAT_ID"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return c, errors.New("config: ALERT_CHAT_ID must be a Telegram user id")
		}

		c.AlertChatID = id
	}

	var missing []string
	if c.BotToken == "" {
		missing = append(missing, "BOT_TOKEN")
	}

	if c.DatabaseURL == "" {
		missing = append(missing, "DATABASE_URL")
	}

	if len(missing) > 0 {
		return c, errors.New("config: missing env " + strings.Join(missing, ", "))
	}

	return c, nil
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}

	return def
}
