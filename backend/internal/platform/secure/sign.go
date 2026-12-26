package secure

import (
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"math/big"
)

// derive makes a key for one purpose out of the installation's key.
func derive(key []byte, purpose string) ([]byte, error) {
	return hkdf.Key(sha256.New, key, nil, purpose, 32)
}

// Fingerprint is a keyed hash, for values with so few possibilities that a plain hash could be undone by
// trying them all: phone numbers and short codes. The kind keeps equal values of different kinds apart.
func (b *Box) Fingerprint(kind, value string) []byte {
	h := hmac.New(sha256.New, b.mac)
	h.Write([]byte(kind + "\x00" + value))
	return h.Sum(nil)
}

// half is the size of each of the two numbers in a P-256 signature.
const half = 32

// Signer signs what a device keeps while it has no connection, so that the device can tell that it came
// from here and is unchanged. Browsers know the algorithm: ECDSA with P-256 and SHA-256.
type Signer struct{ key *ecdsa.PrivateKey }

func NewSigner(key []byte) (*Signer, error) {
	seed, err := derive(key, "offline bundle signature")
	if err != nil {
		return nil, err
	}
	private, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), seed)
	if err != nil {
		return nil, err
	}
	return &Signer{key: private}, nil
}

// PublicKey is the uncompressed point, which browsers call the raw format.
func (s *Signer) PublicKey() ([]byte, error) { return s.key.PublicKey.Bytes() }

// Sign returns both numbers of the signature after each other, as browsers do.
func (s *Signer) Sign(message []byte) ([]byte, error) {
	digest := sha256.Sum256(message)
	r, v, err := ecdsa.Sign(rand.Reader, s.key, digest[:])
	if err != nil {
		return nil, err
	}
	out := make([]byte, 2*half)
	r.FillBytes(out[:half])
	v.FillBytes(out[half:])
	return out, nil
}

// CheckPublicKey refuses anything that is not a P-256 key in the raw format.
func CheckPublicKey(raw []byte) error {
	_, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), raw)
	return err
}

// VerifySignature checks a signature that a browser made.
func VerifySignature(publicKey, message, signature []byte) error {
	key, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), publicKey)
	if err != nil {
		return err
	}
	digest := sha256.Sum256(message)
	if len(signature) != 2*half || !ecdsa.Verify(key, digest[:], new(big.Int).SetBytes(signature[:half]), new(big.Int).SetBytes(signature[half:])) {
		return errors.New("the signature does not match")
	}
	return nil
}

// PushKeys is the pair by which push services recognise this installation. It follows from the
// installation's key, so there is nothing else to configure or lose.
type PushKeys struct {
	// Public goes to every browser, Private nowhere. Both are in the form that browsers use.
	Public, Private string
}

func NewPushKeys(key []byte) (PushKeys, error) {
	seed, err := derive(key, "web push")
	if err != nil {
		return PushKeys{}, err
	}
	private, err := ecdh.P256().NewPrivateKey(seed)
	if err != nil {
		return PushKeys{}, err
	}
	text := base64.RawURLEncoding.EncodeToString
	return PushKeys{Public: text(private.PublicKey().Bytes()), Private: text(seed)}, nil
}
