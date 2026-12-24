package doctorlink

import (
	"bytes"
	"testing"
)

func TestKeyNew(t *testing.T) {
	k := deriveKey("bot-token")

	salt, token, hash, err := k.New()
	if err != nil {
		t.Fatal(err)
	}

	if len(salt) != saltLen || len(hash) != 32 {
		t.Fatalf("salt %d, hash %d bytes", len(salt), len(hash))
	}

	if !ValidFormat(token) {
		t.Fatalf("token %q has invalid format", token)
	}

	if k.Token(salt) != token {
		t.Error("token must be reproducible from salt")
	}

	if !bytes.Equal(Hash(token), hash) {
		t.Error("hash mismatch")
	}

	if deriveKey("other").Token(salt) == token {
		t.Error("another secret must give another token")
	}

	_, token2, _, _ := k.New()
	if token2 == token {
		t.Error("tokens must differ")
	}
}

func TestValidFormat(t *testing.T) {
	tests := []struct {
		token string
		want  bool
	}{
		{deriveKey("x").Token([]byte("salt")), true},
		{"", false},
		{"short", false},
		{"0123456789012345678901234567890123456789012", true},
		{"012345678901234567890123456789012345678901!", false},
		{"01234567890123456789012345678901234567890123", false},
	}
	for _, tt := range tests {
		if got := ValidFormat(tt.token); got != tt.want {
			t.Errorf("%q: got %v, want %v", tt.token, got, tt.want)
		}
	}
}

func TestKeys(t *testing.T) {
	old := NewKeys("bot", "")

	salt, token, hash, err := old.New()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		keys    Keys
		version int16
		want    bool
	}{
		{"тот же токен бота", old, 1, true},
		{"появился отдельный секрет", NewKeys("bot", "s"), 1, true},
		{"сменился токен бота", NewKeys("bot2", "s"), 1, false},
		{"неизвестная версия", old, 2, false},
	}
	for _, tt := range tests {
		if got, ok := tt.keys.Token(tt.version, salt, hash); ok != tt.want || (ok && got != token) {
			t.Errorf("%s: %q, %v", tt.name, got, ok)
		}
	}

	// Ссылка на отдельном секрете не зависит от токена бота.
	k := NewKeys("bot", "s")

	salt, token, hash, err = k.New()
	if err != nil {
		t.Fatal(err)
	}

	if got, ok := NewKeys("bot2", "s").Token(k.Current, salt, hash); !ok || got != token || k.Current != 2 {
		t.Errorf("ссылка на LINK_SECRET: %v, версия %d", ok, k.Current)
	}
}
