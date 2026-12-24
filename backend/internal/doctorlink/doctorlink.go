// Package doctorlink — токены ссылок для врача (отчёт без входа, только просмотр).
//
// Токен не хранится в БД. Для каждой ссылки хранится случайная соль, а токен — это
// HMAC-SHA256(ключ сервера, соль): так пользователь может снова увидеть свою ссылку, а утечка
// одной базы не даёт её открыть. Для поиска по токену в БД лежит sha256(токен), поэтому ссылка
// открывается и после смены ключа.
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
	// DefaultPeriod — за какой период отчёт, если приложение его не назвало (открыто до обновления).
	DefaultPeriod = "3m"
	// PathPrefix — путь публичной страницы: /d/<токен>.
	PathPrefix = "/d/"

	saltLen  = 32
	tokenLen = 43 // base64url без паддинга от 32 байт
)

var enc = base64.RawURLEncoding

// Версии ключа: из чего он выведен. Хранятся в doctor_links.key_version.
const (
	keyFromBot    int16 = 1 // токен бота
	keyFromSecret int16 = 2 // LINK_SECRET
)

// Key — ключ HMAC, выведенный из секрета сервера.
type Key []byte

// Keys — ключи сервера по версиям: новые ссылки выпускаются на Current.
type Keys struct {
	Current int16
	by      map[int16]Key
}

// NewKeys выводит ключи из токена бота и отдельного секрета ссылок. Без secret остаётся первый.
func NewKeys(botToken, secret string) Keys {
	k := Keys{Current: keyFromBot, by: map[int16]Key{keyFromBot: deriveKey(botToken)}}
	if secret != "" {
		k.Current = keyFromSecret
		k.by[keyFromSecret] = deriveKey(secret)
	}

	return k
}

// New создаёт ссылку на текущем ключе.
func (k Keys) New() (salt []byte, token string, hash []byte, err error) { return k.by[k.Current].New() }

// Token восстанавливает токен ссылки; ok = false — ключ с тех пор сменился.
func (k Keys) Token(version int16, salt, hash []byte) (token string, ok bool) {
	key := k.by[version]
	if key == nil {
		return "", false
	}

	token = key.Token(salt)

	return token, hmac.Equal(Hash(token), hash)
}

func deriveKey(secret string) Key {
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
