package verify

import (
	"crypto/sha256"
	"crypto/sha512"
	"fmt"
	"strings"
	"testing"
)

func TestParseChecksums(t *testing.T) {
	s256, s512 := fmt.Sprintf("%x", sha256.Sum256([]byte("x"))), fmt.Sprintf("%x", sha512.Sum512([]byte("x")))
	tests := []struct{ name, line, file string }{
		{"text mode", s256 + "  a.iso", "a.iso"},
		{"binary mode, as used by Ubuntu", s256 + " *a.iso", "a.iso"},
		{"SHA-512", s512 + "  a.iso", "a.iso"},
		{"upper case", strings.ToUpper(s256) + "  a.iso", "a.iso"},
		{"BSD style, as used by Fedora", "# a.iso: 1 bytes\nSHA256 (a.iso) = " + s256, "a.iso"},
		{"current directory", s256 + "  ./a.iso", "a.iso"},
		{"space in name", s256 + "  a b.iso", "a b.iso"},
		{"Windows line endings", s256 + "  a.iso\r\n", "a.iso"},
		{"both algorithms", s512 + "  a.iso\n" + strings.Repeat("0", 64) + "  a.iso", "a.iso"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sums, err := ParseChecksums([]byte(tt.line))
			if err != nil {
				t.Fatal(err)
			}
			if err := sums[tt.file].Check(strings.NewReader("x")); err != nil {
				t.Error(err)
			}
			if err := sums[tt.file].Check(strings.NewReader("y")); err == nil {
				t.Error("wrong content passed")
			}
		})
	}
}

func TestParseChecksumsInvalid(t *testing.T) {
	for name, data := range map[string]string{
		"empty":       "",
		"HTML":        "<html>404</html>",
		"MD5 only":    strings.Repeat("a", 32) + "  a.iso",
		"conflicting": strings.Repeat("a", 64) + "  a.iso\n" + strings.Repeat("b", 64) + "  a.iso",
	} {
		if _, err := ParseChecksums([]byte(data)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestCheckWithoutChecksum(t *testing.T) {
	if err := Checksum(nil).Check(strings.NewReader("")); err == nil {
		t.Error("a missing checksum passed")
	}
}
