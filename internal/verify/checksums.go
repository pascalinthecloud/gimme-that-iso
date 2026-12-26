// Package verify checks files against checksums and OpenPGP signatures.
package verify

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"regexp"
	"strings"
)

// Checksum is a decoded SHA-256 or SHA-512 digest. The two are told apart by length.
type Checksum []byte

// Checksums maps file names to their checksums.
type Checksums map[string]Checksum

var (
	// "<digest>  name" (text mode) or "<digest> *name" (binary mode), as written by sha256sum.
	gnuLine = regexp.MustCompile(`^([0-9a-fA-F]{64}|[0-9a-fA-F]{128}) [ *]?(.+)$`)
	// "SHA256 (name) = <digest>", as written by sha256sum --tag and used by Fedora.
	bsdLine = regexp.MustCompile(`^SHA(?:256|512) \((.+)\) = ([0-9a-fA-F]{64}|[0-9a-fA-F]{128})$`)
)

// ParseChecksums reads a SHA256SUMS or SHA512SUMS style file. Lines in other
// formats, such as comments or weaker hashes, are ignored. If a file is listed
// with both algorithms, SHA-512 is used.
func ParseChecksums(data []byte) (Checksums, error) {
	sums := make(Checksums)
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		var name, digest string
		if m := bsdLine.FindStringSubmatch(line); m != nil {
			name, digest = m[1], m[2]
		} else if m := gnuLine.FindStringSubmatch(line); m != nil {
			name, digest = m[2], m[1]
		} else {
			continue
		}
		name = strings.TrimPrefix(name, "./")

		sum, err := hex.DecodeString(digest)
		if err != nil {
			return nil, fmt.Errorf("invalid checksum for %s: %w", name, err)
		}
		if known, ok := sums[name]; ok {
			if len(known) == len(sum) && !bytes.Equal(known, sum) {
				return nil, fmt.Errorf("conflicting checksums for %s", name)
			}
			if len(known) > len(sum) {
				continue
			}
		}
		sums[name] = sum
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(sums) == 0 {
		return nil, errors.New("no SHA-256 or SHA-512 checksums found")
	}
	return sums, nil
}

// Names returns the listed file names in no particular order.
func (c Checksums) Names() []string {
	names := make([]string, 0, len(c))
	for name := range c {
		names = append(names, name)
	}
	return names
}

// Check returns an error unless the content of r has this checksum.
func (c Checksum) Check(r io.Reader) error {
	var h hash.Hash
	switch len(c) {
	case sha256.Size:
		h = sha256.New()
	case sha512.Size:
		h = sha512.New()
	default:
		return fmt.Errorf("unsupported checksum length: %d bytes", len(c))
	}
	if _, err := io.Copy(h, r); err != nil {
		return fmt.Errorf("calculate checksum: %w", err)
	}
	if got := h.Sum(nil); !bytes.Equal(got, c) {
		return fmt.Errorf("checksum mismatch: expected %x, got %x", []byte(c), got)
	}
	return nil
}
