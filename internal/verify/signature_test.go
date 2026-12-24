package verify

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalinthecloud/gimme-that-iso/internal/latest"
	"github.com/pascalinthecloud/gimme-that-iso/internal/pgptest"
)

func load(t *testing.T, data []byte, fingerprint string) *Keyring {
	t.Helper()
	k, err := LoadKeyring(data, fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestVerifyDetached(t *testing.T) {
	key, other := pgptest.NewKey(t), pgptest.NewKey(t)
	data := []byte("data")

	for name, public := range map[string][]byte{
		"binary key":           key.Public(),
		"armored key":          key.ArmoredPublic(),
		"several armor blocks": append(other.ArmoredPublic(), key.ArmoredPublic()...),
		"after a broken block": append([]byte("-----BEGIN PGP PUBLIC KEY BLOCK-----\n\nbroken\n"), key.ArmoredPublic()...),
	} {
		k := load(t, public, "")
		for _, sig := range [][]byte{key.Sign(data), key.SignBinary(data)} {
			if err := k.VerifyDetached(bytes.NewReader(data), sig); err != nil {
				t.Errorf("%s: %v", name, err)
			}
			if err := k.VerifyDetached(bytes.NewReader([]byte("tampered")), sig); err == nil {
				t.Errorf("%s: tampered data passed", name)
			}
		}
	}

	k := load(t, key.Public(), "")
	for name, sig := range map[string][]byte{
		"other key":   other.Sign(data),
		"empty":       {},
		"not a sig":   key.ArmoredPublic(),
		"clearsigned": key.Clearsign("data"),
	} {
		if err := k.VerifyDetached(bytes.NewReader(data), sig); err == nil {
			t.Errorf("%s: signature passed", name)
		}
	}
}

func TestLoadKeyringFingerprint(t *testing.T) {
	key, other := pgptest.NewKey(t), pgptest.NewKey(t)
	both := append(other.Public(), key.Public()...)

	k := load(t, both, key.Fingerprint())
	if err := k.VerifyDetached(bytes.NewReader(nil), key.Sign(nil)); err != nil {
		t.Error(err)
	}
	if err := k.VerifyDetached(bytes.NewReader(nil), other.Sign(nil)); err == nil {
		t.Error("a key other than the pinned one was trusted")
	}
	if _, err := LoadKeyring(other.Public(), key.Fingerprint()); err == nil {
		t.Error("a keyring without the pinned key was accepted")
	}
	for _, data := range []string{"", "<html>not found</html>", "-----BEGIN PGP PUBLIC KEY BLOCK-----\n"} {
		if _, err := LoadKeyring([]byte(data), ""); err == nil {
			t.Errorf("LoadKeyring(%q) succeeded", data)
		}
	}
}

func TestOpenClearsigned(t *testing.T) {
	key := pgptest.NewKey(t)
	k := load(t, key.Public(), "")
	msg := key.Clearsign("# comment\ntrusted\n")

	// Text around the signed message is not authenticated and must not be returned.
	wrapped := append([]byte("Hash: SHA256\nevil\n-----x\n"), msg...)
	wrapped = append(wrapped, "evil\n"...)
	for _, data := range [][]byte{msg, wrapped} {
		got, err := k.OpenClearsigned(data)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(got, []byte("trusted")) || bytes.Contains(got, []byte("evil")) {
			t.Errorf("OpenClearsigned() = %q", got)
		}
	}

	for name, data := range map[string][]byte{
		"tampered":  bytes.Replace(msg, []byte("trusted"), []byte("evil"), 1),
		"other key": pgptest.NewKey(t).Clearsign("trusted\n"),
		"unsigned":  []byte("trusted\n"),
	} {
		if _, err := k.OpenClearsigned(data); err == nil {
			t.Errorf("%s: message passed", name)
		}
	}
}

// Guards compatibility with files published by a real distribution.
func TestUbuntuRelease(t *testing.T) {
	read := func(name string) []byte {
		data, err := os.ReadFile(filepath.Join("testdata", "ubuntu", name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	sumsFile := read("SHA256SUMS")
	k := load(t, read("key.asc"), "843938df228d22f7b3742bc0d94aa3f0efe21092")
	if err := k.VerifyDetached(bytes.NewReader(sumsFile), read("SHA256SUMS.gpg")); err != nil {
		t.Fatal(err)
	}
	sums, err := ParseChecksums(sumsFile)
	if err != nil {
		t.Fatal(err)
	}
	got, err := latest.Find("ubuntu-*-desktop-amd64.iso", sums.Names())
	if want := "ubuntu-24.04.5.1-desktop-amd64.iso"; err != nil || got != want {
		t.Errorf("latest = %q, %v; want %q", got, err, want)
	}
}
