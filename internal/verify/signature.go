package verify

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/ProtonMail/go-crypto/openpgp/clearsign"
)

const armorPrefix = "-----BEGIN PGP "

// Keyring holds the public keys trusted for one ISO.
type Keyring struct {
	entities openpgp.EntityList
}

// LoadKeyring reads public keys in binary form or as one or more armored blocks.
// If fingerprint is set, only the primary key with that fingerprint is trusted.
func LoadKeyring(data []byte, fingerprint string) (*Keyring, error) {
	entities, err := readKeys(data)
	if err != nil {
		return nil, fmt.Errorf("read public key: %w", err)
	}
	if fingerprint == "" {
		return &Keyring{entities}, nil
	}

	var found []string
	for _, e := range entities {
		fp := hex.EncodeToString(e.PrimaryKey.Fingerprint)
		if strings.EqualFold(fp, fingerprint) {
			return &Keyring{openpgp.EntityList{e}}, nil
		}
		found = append(found, fp)
	}
	return nil, fmt.Errorf("no public key with fingerprint %s, found: %s", fingerprint, strings.Join(found, ", "))
}

func readKeys(data []byte) (openpgp.EntityList, error) {
	if !bytes.Contains(data, []byte(armorPrefix)) {
		entities, err := openpgp.ReadKeyRing(bytes.NewReader(data))
		if err == nil && len(entities) == 0 {
			err = errors.New("no keys found")
		}
		return entities, err
	}

	// Distributions such as Fedora publish several armored blocks in one file.
	// Splitting them up front keeps one unsupported key from hiding the others.
	var (
		entities openpgp.EntityList
		errs     []error
	)
	const header = armorPrefix + "PUBLIC KEY BLOCK-----"
	for _, block := range bytes.Split(data, []byte(header))[1:] {
		keys, err := openpgp.ReadArmoredKeyRing(io.MultiReader(strings.NewReader(header), bytes.NewReader(block)))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		entities = append(entities, keys...)
	}
	if len(entities) == 0 {
		return nil, errors.Join(append(errs, errors.New("no usable public keys found"))...)
	}
	return entities, nil
}

// VerifyDetached checks a detached signature, armored or binary, over signed.
func (k *Keyring) VerifyDetached(signed io.Reader, signature []byte) error {
	var sig io.Reader = bytes.NewReader(signature)
	if bytes.Contains(signature, []byte(armorPrefix)) {
		block, err := armor.Decode(sig)
		if err != nil {
			return fmt.Errorf("read signature: %w", err)
		}
		if block.Type != openpgp.SignatureType {
			return fmt.Errorf("expected a detached signature, got %q", block.Type)
		}
		sig = block.Body
	}
	if _, err := openpgp.CheckDetachedSignature(k.entities, signed, sig, nil); err != nil {
		return fmt.Errorf("signature check failed: %w", err)
	}
	return nil
}

// OpenClearsigned verifies a cleartext-signed message and returns the text covered
// by the signature. Callers must use only the returned text: anything around the
// signed message in data is not authenticated.
func (k *Keyring) OpenClearsigned(data []byte) ([]byte, error) {
	block, _ := clearsign.Decode(data)
	if block == nil {
		return nil, errors.New("no cleartext-signed message found")
	}
	if _, err := block.VerifySignature(k.entities, nil); err != nil {
		return nil, fmt.Errorf("signature check failed: %w", err)
	}
	return block.Plaintext, nil
}
