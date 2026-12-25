package secure

import (
	"bytes"
	"testing"
)

func TestSigner(t *testing.T) {
	t.Parallel()
	key := bytes.Repeat([]byte{7}, 32)
	a, err := NewSigner(key)
	if err != nil {
		t.Fatal(err)
	}
	again, err := NewSigner(key)
	if err != nil {
		t.Fatal(err)
	}
	other, err := NewSigner(bytes.Repeat([]byte{8}, 32))
	if err != nil {
		t.Fatal(err)
	}
	public, err := again.PublicKey()
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := other.PublicKey()
	if err != nil {
		t.Fatal(err)
	}
	signature, err := a.Sign([]byte("who may come in"))
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifySignature(public, []byte("who may come in"), signature); err != nil {
		t.Errorf("the same key after a restart: %v", err)
	}
	for name, err := range map[string]error{
		"another text":        VerifySignature(public, []byte("everyone may come in"), signature),
		"another key":         VerifySignature(foreign, []byte("who may come in"), signature),
		"half a signature":    VerifySignature(public, []byte("who may come in"), signature[:32]),
		"no signature":        VerifySignature(public, []byte("who may come in"), nil),
		"no key":              VerifySignature(nil, []byte("who may come in"), signature),
		"a point off a curve": CheckPublicKey(append([]byte{4}, make([]byte, 64)...)),
	} {
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestFingerprint(t *testing.T) {
	t.Parallel()
	box, err := NewBox(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(box.Fingerprint("phone", "9876543210"), box.Fingerprint("phone", "9876543210")) {
		t.Error("the same number has two fingerprints")
	}
	if bytes.Equal(box.Fingerprint("phone", "9876543210"), box.Fingerprint("code", "9876543210")) {
		t.Error("a fingerprint does not depend on its kind")
	}
}
