package doctorlink

import (
	"bytes"
	"testing"
)

func TestKeyNew(t *testing.T) {
	k := DeriveKey("bot-token")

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

	if DeriveKey("other").Token(salt) == token {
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
		{DeriveKey("x").Token([]byte("salt")), true},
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
