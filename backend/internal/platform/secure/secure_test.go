package secure

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/alexedwards/argon2id"
)

var testParams = argon2id.Params{Memory: 64, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}

func TestHasher(t *testing.T) {
	h, err := NewHasher(testParams)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := h.Hash(t.Context(), "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, password, hash string
		want                 bool
	}{
		{"right password", "correct horse battery", hash, true},
		{"wrong password", "incorrect", hash, false},
		{"no account", "no account has this password", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := h.Verify(t.Context(), tc.password, tc.hash)
			if err != nil || got != tc.want {
				t.Fatalf("got %v, %v; want %v", got, err, tc.want)
			}
		})
	}
}

func TestHasherIsBounded(t *testing.T) {
	h, err := NewHasher(testParams)
	if err != nil {
		t.Fatal(err)
	}
	for range cap(h.slots) {
		h.slots <- struct{}{}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	if _, err := h.Hash(ctx, "x"); err == nil {
		t.Fatal("hashing started although every slot was taken")
	}
}

func TestBox(t *testing.T) {
	box, err := NewBox(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	sealed := box.Seal([]byte("secret"), []byte("alice"))
	if bytes.Contains(sealed, []byte("secret")) {
		t.Fatal("plaintext is visible")
	}
	if got, err := box.Open(sealed, []byte("alice")); err != nil || string(got) != "secret" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := box.Open(sealed, []byte("bob")); err == nil {
		t.Fatal("opened for a different owner")
	}
	sealed[len(sealed)-1] ^= 1
	if _, err := box.Open(sealed, []byte("alice")); err == nil {
		t.Fatal("opened after tampering")
	}
}
