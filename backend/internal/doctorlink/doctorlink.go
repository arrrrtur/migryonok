// Package doctorlink — токены ссылок для врача (отчёт без входа, только просмотр).
//
// Токен не хранится в БД. Для каждой ссылки хранится случайная соль, а токен — это
// HMAC-SHA256(ключ сервера, соль): так пользователь может снова увидеть свою ссылку, а утечка
// одной базы не даёт её открыть. Для поиска по токену в БД лежит sha256(токен).
package doctorlink

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"time"
)

const (
	// TTL — сколько живёт ссылка.
	TTL = 7 * 24 * time.Hour
	// Period — за какой период ссылка показывает отчёт.
	Period = "3m"
	// PathPrefix — путь публичной страницы: /d/<токен>.
	PathPrefix = "/d/"

	saltLen  = 32
	tokenLen = 43 // base64url без паддинга от 32 байт
)

var enc = base64.RawURLEncoding

// Key — ключ HMAC, выведенный из секрета сервера (токена бота), чтобы не заводить ещё один секрет.
type Key []byte

// DeriveKey выводит ключ ссылок из секрета сервера.
func DeriveKey(secret string) Key {
	m := hmac.New(sha256.New, []byte("migryonok/doctor-link/v1"))
	m.Write([]byte(secret))

	return m.Sum(nil)
}

// Token — токен ссылки по её соли.
func (k Key) Token(salt []byte) string {
	m := hmac.New(sha256.New, k)
	m.Write(salt)

	return enc.EncodeToString(m.Sum(nil))
}

// New создаёт соль новой ссылки, её токен и хэш токена для БД.
func (k Key) New() (salt []byte, token string, hash []byte, err error) {
	salt = make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return nil, "", nil, err
	}

	token = k.Token(salt)

	return salt, token, Hash(token), nil
}

// Hash — sha256 токена, по нему ищем ссылку в БД.
func Hash(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// ValidFormat отсекает заведомо мусорные токены до похода в БД.
func ValidFormat(token string) bool {
	if len(token) != tokenLen {
		return false
	}

	_, err := enc.DecodeString(token)

	return err == nil
}

// Path — путь публичной страницы ссылки.
func Path(token string) string { return PathPrefix + token }
