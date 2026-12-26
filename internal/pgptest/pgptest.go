// Package pgptest creates OpenPGP keys and signatures for tests.
package pgptest

import (
	"bytes"
	"encoding/hex"
	"io"
	"testing"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/ProtonMail/go-crypto/openpgp/clearsign"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
)

// Key is a signing key.
type Key struct {
	t      testing.TB
	entity *openpgp.Entity
}

// NewKey generates a key.
func NewKey(t testing.TB) *Key {
	t.Helper()
	e, err := openpgp.NewEntity("Test", "", "test@example.invalid", &packet.Config{Algorithm: packet.PubKeyAlgoEdDSA})
	must(t, err)
	return &Key{t, e}
}

// Fingerprint returns the hexadecimal fingerprint of the primary key.
func (k *Key) Fingerprint() string {
	return hex.EncodeToString(k.entity.PrimaryKey.Fingerprint)
}

// Public returns the binary public key.
func (k *Key) Public() []byte {
	k.t.Helper()
	var buf bytes.Buffer
	must(k.t, k.entity.Serialize(&buf))
	return buf.Bytes()
}

// ArmoredPublic returns the armored public key.
func (k *Key) ArmoredPublic() []byte {
	k.t.Helper()
	var buf bytes.Buffer
	w, err := armor.Encode(&buf, openpgp.PublicKeyType, nil)
	must(k.t, err)
	must(k.t, k.entity.Serialize(w))
	must(k.t, w.Close())
	buf.WriteByte('\n')
	return buf.Bytes()
}

// Sign returns an armored detached signature.
func (k *Key) Sign(data []byte) []byte {
	k.t.Helper()
	var buf bytes.Buffer
	must(k.t, openpgp.ArmoredDetachSign(&buf, k.entity, bytes.NewReader(data), nil))
	return buf.Bytes()
}

// SignBinary returns a binary detached signature.
func (k *Key) SignBinary(data []byte) []byte {
	k.t.Helper()
	var buf bytes.Buffer
	must(k.t, openpgp.DetachSign(&buf, k.entity, bytes.NewReader(data), nil))
	return buf.Bytes()
}

// Clearsign returns a cleartext-signed message.
func (k *Key) Clearsign(text string) []byte {
	k.t.Helper()
	var buf bytes.Buffer
	w, err := clearsign.Encode(&buf, k.entity.PrivateKey, nil)
	must(k.t, err)
	_, err = io.WriteString(w, text)
	must(k.t, err)
	must(k.t, w.Close())
	buf.WriteByte('\n')
	return buf.Bytes()
}

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
