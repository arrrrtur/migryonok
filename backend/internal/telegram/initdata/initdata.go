// Package initdata проверяет подпись initData, которую Telegram передаёт в Mini App.
//
// Алгоритм: https://core.telegram.org/bots/webapps#validating-data-received-via-the-mini-app
//
//	secret_key = HMAC_SHA256(key="WebAppData", msg=bot_token)
//	hash       = hex(HMAC_SHA256(key=secret_key, msg=data_check_string))
//
// data_check_string — все поля, кроме hash, отсортированные по ключу,
// в виде "key=value", соединённые символом '\n'.
package initdata

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	ErrNoHash      = errors.New("initdata: hash is missing")
	ErrBadHash     = errors.New("initdata: hash mismatch")
	ErrExpired     = errors.New("initdata: auth_date is too old")
	ErrNoUser      = errors.New("initdata: user is missing")
	ErrBadAuthDate = errors.New("initdata: auth_date is invalid")
)

// User — пользователь Telegram из initData.
type User struct {
	ID           int64  `json:"id"`
	FirstName    string `json:"first_name"`
	LastName     string `json:"last_name,omitempty"`
	Username     string `json:"username,omitempty"`
	LanguageCode string `json:"language_code,omitempty"`
	IsPremium    bool   `json:"is_premium,omitempty"`
	AllowsWrite  bool   `json:"allows_write_to_pm,omitempty"`
}

// Data — проверенные данные запуска.
type Data struct {
	User       User
	AuthDate   time.Time
	QueryID    string
	StartParam string
}

// Validate проверяет подпись raw (строка initData как есть) токеном бота и
// возраст auth_date. maxAge <= 0 отключает проверку возраста.
func Validate(raw, botToken string, maxAge time.Duration, now time.Time) (Data, error) {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return Data{}, fmt.Errorf("initdata: parse: %w", err)
	}

	hash := values.Get("hash")
	if hash == "" {
		return Data{}, ErrNoHash
	}

	if !hmac.Equal([]byte(Sign(values, botToken)), []byte(hash)) {
		return Data{}, ErrBadHash
	}

	authUnix, err := strconv.ParseInt(values.Get("auth_date"), 10, 64)
	if err != nil {
		return Data{}, ErrBadAuthDate
	}

	authDate := time.Unix(authUnix, 0).UTC()
	if maxAge > 0 && now.Sub(authDate) > maxAge {
		return Data{}, ErrExpired
	}

	rawUser := values.Get("user")
	if rawUser == "" {
		return Data{}, ErrNoUser
	}

	var u User
	if err := json.Unmarshal([]byte(rawUser), &u); err != nil {
		return Data{}, fmt.Errorf("initdata: user: %w", err)
	}

	if u.ID == 0 {
		return Data{}, ErrNoUser
	}

	return Data{
		User:       u,
		AuthDate:   authDate,
		QueryID:    values.Get("query_id"),
		StartParam: values.Get("start_param"),
	}, nil
}

// Sign считает hash для набора полей (поле hash игнорируется).
// Экспортирована для тестов и локальной разработки.
func Sign(values url.Values, botToken string) string {
	keys := make([]string, 0, len(values))
	for k := range values {
		if k != "hash" {
			keys = append(keys, k)
		}
	}

	sort.Strings(keys)

	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, k+"="+values.Get(k))
	}

	secret := hmacSHA256([]byte("WebAppData"), []byte(botToken))

	return hex.EncodeToString(hmacSHA256(secret, []byte(strings.Join(pairs, "\n"))))
}

func hmacSHA256(key, msg []byte) []byte {
	m := hmac.New(sha256.New, key)
	m.Write(msg)

	return m.Sum(nil)
}
