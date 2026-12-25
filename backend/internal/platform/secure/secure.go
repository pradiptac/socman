// Package secure wraps the cryptographic primitives the platform uses. It contains no algorithms of
// its own: see ADR-0005.
package secure

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"runtime"

	"github.com/alexedwards/argon2id"
)

// NewToken returns 256 random bits for the client and the hash to store.
func NewToken() (token string, hash []byte) {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // Never fails: crypto/rand aborts the program instead.
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token)
}

// HashToken is a plain SHA-256. That is enough only because tokens are random; never use it for
// passwords.
func HashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// Hasher hashes passwords with Argon2id, a few at a time so that a burst of sign-ins cannot exhaust
// memory.
type Hasher struct {
	params *argon2id.Params
	slots  chan struct{}
	dummy  string
}

// DefaultParams follow the second recommendation of RFC 9106: 64 MiB and three passes.
var DefaultParams = argon2id.Params{Memory: 64 * 1024, Iterations: 3, Parallelism: 4, SaltLength: 16, KeyLength: 32}

func NewHasher(params argon2id.Params) (*Hasher, error) {
	dummy, err := argon2id.CreateHash("no account has this password", &params)
	if err != nil {
		return nil, err
	}
	return &Hasher{params: &params, slots: make(chan struct{}, max(2, runtime.NumCPU())), dummy: dummy}, nil
}

func (h *Hasher) acquire(ctx context.Context) (release func(), err error) {
	select {
	case h.slots <- struct{}{}:
		return func() { <-h.slots }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (h *Hasher) Hash(ctx context.Context, password string) (string, error) {
	release, err := h.acquire(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	return argon2id.CreateHash(password, h.params)
}

// Verify does the same work when hash is empty, so timing does not reveal whether an account exists.
func (h *Hasher) Verify(ctx context.Context, password, hash string) (bool, error) {
	release, err := h.acquire(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	if hash == "" {
		_, err := argon2id.ComparePasswordAndHash(password, h.dummy)
		return false, err
	}
	return argon2id.ComparePasswordAndHash(password, hash)
}

// keyVersion prefixes every ciphertext so that keys can be rotated later.
const keyVersion byte = 1

// Box encrypts small secrets at rest with AES-256-GCM.
type Box struct {
	aead cipher.AEAD
	mac  []byte
}

func NewBox(key []byte) (*Box, error) {
	if len(key) != 32 {
		return nil, errors.New("encryption key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	mac, err := derive(key, "fingerprint")
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead, mac: mac}, nil
}

// Seal binds the ciphertext to its owner, so it cannot be moved to another row.
func (b *Box) Seal(plaintext, owner []byte) []byte {
	return b.aead.Seal([]byte{keyVersion}, nil, plaintext, owner) //nolint:gosec // This AEAD makes its own random nonce.
}

func (b *Box) Open(ciphertext, owner []byte) ([]byte, error) {
	if len(ciphertext) == 0 || ciphertext[0] != keyVersion {
		return nil, errors.New("unknown encryption key version")
	}
	plaintext, err := b.aead.Open(nil, nil, ciphertext[1:], owner)
	if err != nil {
		return nil, fmt.Errorf("decrypt: %w", err)
	}
	return plaintext, nil
}
