package initdata

import (
	"errors"
	"net/url"
	"strconv"
	"testing"
	"time"
)

const token = "123456:TEST-TOKEN"

func signed(t *testing.T, authDate time.Time, user string) string {
	t.Helper()

	v := url.Values{}
	v.Set("auth_date", strconv.FormatInt(authDate.Unix(), 10))
	v.Set("query_id", "AAH")

	if user != "" {
		v.Set("user", user)
	}

	v.Set("hash", Sign(v, token))

	return v.Encode()
}

func TestValidate(t *testing.T) {
	now := time.Date(2026, 11, 29, 18, 0, 0, 0, time.UTC)
	user := `{"id":42,"first_name":"Artur","language_code":"ru"}`

	t.Run("валидная подпись", func(t *testing.T) {
		d, err := Validate(signed(t, now.Add(-time.Minute), user), token, time.Hour, now)
		if err != nil {
			t.Fatal(err)
		}

		if d.User.ID != 42 || d.User.LanguageCode != "ru" || d.QueryID != "AAH" {
			t.Fatalf("unexpected data: %+v", d)
		}
	})

	t.Run("чужой токен", func(t *testing.T) {
		_, err := Validate(signed(t, now, user), "other:token", time.Hour, now)
		if !errors.Is(err, ErrBadHash) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("подменили пользователя", func(t *testing.T) {
		raw := signed(t, now, user)
		v, _ := url.ParseQuery(raw)
		v.Set("user", `{"id":1,"first_name":"Mallory"}`)

		_, err := Validate(v.Encode(), token, time.Hour, now)
		if !errors.Is(err, ErrBadHash) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("просрочено", func(t *testing.T) {
		_, err := Validate(signed(t, now.Add(-25*time.Hour), user), token, 24*time.Hour, now)
		if !errors.Is(err, ErrExpired) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("нет hash", func(t *testing.T) {
		_, err := Validate("auth_date=1&user=%7B%7D", token, 0, now)
		if !errors.Is(err, ErrNoHash) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("нет пользователя", func(t *testing.T) {
		_, err := Validate(signed(t, now, ""), token, 0, now)
		if !errors.Is(err, ErrNoUser) {
			t.Fatalf("got %v", err)
		}
	})
}
