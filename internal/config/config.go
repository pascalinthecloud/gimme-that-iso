// Package config loads and validates the list of ISOs to download.
package config

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/pascalinthecloud/gimme-that-iso/internal/latest"
)

// VerificationType says how the authenticity of an ISO is established.
type VerificationType string

const (
	// ChecksumSigned means a detached signature covers the checksum file.
	ChecksumSigned VerificationType = "checksum_signed"
	// ChecksumEmbedded means the checksum file is a cleartext-signed message.
	ChecksumEmbedded VerificationType = "checksum_embedded"
	// ISOSigned means a detached signature covers the ISO itself.
	ISOSigned VerificationType = "iso_signed"
	// None disables verification. It has to be requested explicitly.
	None VerificationType = "none"
)

// ISO is a single file to download.
type ISO struct {
	Name             string           `json:"name"`
	URL              string           `json:"url"`
	SignatureURL     string           `json:"signature_url"`
	ChecksumFileURL  string           `json:"checksum_file_url"`
	GPGKeyURL        string           `json:"gpg_key_url"`
	GPGFingerprint   string           `json:"gpg_fingerprint"`
	VerificationType VerificationType `json:"verification_type"`
}

// Config is the content of the configuration file.
type Config struct {
	ISOs []ISO `json:"isos"`
}

// Load reads, normalises and validates the configuration file at filePath.
func Load(filePath string) (*Config, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	cfg, err := Parse(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filePath, err)
	}
	return cfg, nil
}

// Parse reads a configuration. Unknown fields are rejected, because a misspelled
// verification field must not silently weaken verification.
func Parse(r io.Reader) (*Config, error) {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()

	var cfg Config
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("invalid JSON: unexpected data after the configuration object")
	}
	if len(cfg.ISOs) == 0 {
		return nil, errors.New("no ISOs configured")
	}

	var errs []error
	for i := range cfg.ISOs {
		iso := &cfg.ISOs[i]
		if err := iso.normalise(); err != nil {
			errs = append(errs, fmt.Errorf("isos[%d] (%q): %w", i, iso.Name, err))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// FileName returns the last path segment of the download URL. It may contain a
// version wildcard.
func (iso ISO) FileName() string {
	u, err := url.Parse(iso.URL)
	if err != nil {
		return ""
	}
	return path.Base(u.Path)
}

// ResolveURL returns the download URL with its file name replaced by fileName.
func (iso ISO) ResolveURL(fileName string) (string, error) {
	u, err := url.Parse(iso.URL)
	if err != nil {
		return "", err
	}
	if path.Base(u.Path) == fileName {
		return iso.URL, nil
	}
	u.Path = path.Join(path.Dir(u.Path), fileName)
	u.RawPath = ""
	return u.String(), nil
}

func (iso *ISO) normalise() error {
	iso.GPGFingerprint = strings.ToLower(strings.Join(strings.Fields(iso.GPGFingerprint), ""))
	if iso.VerificationType == "" {
		iso.VerificationType = iso.inferType()
	}

	var errs []error
	fail := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	if strings.TrimSpace(iso.Name) == "" {
		fail("name is required")
	}
	iso.validateURLs(fail)
	iso.validateVerification(fail)
	return errors.Join(errs...)
}

// inferType supports configurations without a verification_type. It never infers
// None, so leaving out verification is always a deliberate choice.
func (iso *ISO) inferType() VerificationType {
	switch {
	case iso.SignatureURL == "":
		return ""
	case strings.HasSuffix(iso.SignatureURL, ".iso.asc"), iso.ChecksumFileURL == "":
		return ISOSigned
	default:
		return ChecksumSigned
	}
}

func (iso *ISO) validateURLs(fail func(string, ...any)) {
	for _, field := range []struct{ name, value string }{
		{"url", iso.URL},
		{"signature_url", iso.SignatureURL},
		{"checksum_file_url", iso.ChecksumFileURL},
		{"gpg_key_url", iso.GPGKeyURL},
	} {
		if field.value == "" {
			if field.name == "url" {
				fail("url is required")
			}
			continue
		}
		u, err := url.Parse(field.value)
		if err != nil {
			fail("%s is invalid: %w", field.name, err)
			continue
		}
		if (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			fail("%s must be an absolute http or https URL", field.name)
		}
		if field.name != "url" {
			if strings.Contains(u.Path, latest.Wildcard) {
				fail("%s must not contain a %q wildcard", field.name, latest.Wildcard)
			}
			continue
		}

		name := path.Base(u.Path)
		if name == "." || name == "/" || strings.HasSuffix(u.Path, "/") || strings.Contains(name, `\`) || !filepath.IsLocal(name) {
			fail("url must end in a file name")
		}
		if strings.Contains(path.Dir(u.Path), latest.Wildcard) || strings.Count(name, latest.Wildcard) > 1 {
			fail("url may contain a single %q wildcard, and only in the file name", latest.Wildcard)
		}
	}
}

func (iso *ISO) validateVerification(fail func(string, ...any)) {
	required := func(name, value string) {
		if value == "" {
			fail("%s is required for verification_type %q", name, iso.VerificationType)
		}
	}

	switch iso.VerificationType {
	case ChecksumSigned:
		required("signature_url", iso.SignatureURL)
		required("checksum_file_url", iso.ChecksumFileURL)
	case ChecksumEmbedded:
		required("checksum_file_url", iso.ChecksumFileURL)
	case ISOSigned:
		required("signature_url", iso.SignatureURL)
	case None:
		if iso.SignatureURL != "" || iso.ChecksumFileURL != "" || iso.GPGKeyURL != "" || iso.GPGFingerprint != "" {
			fail("verification_type %q cannot be combined with other verification fields", None)
		}
	case "":
		fail("no verification configured; set verification_type, or set it to %q to download without verification", None)
	default:
		fail("unknown verification_type %q", iso.VerificationType)
	}

	hasSums := iso.VerificationType == ChecksumSigned || iso.VerificationType == ChecksumEmbedded
	if latest.IsPattern(iso.FileName()) && !hasSums {
		fail("a %q wildcard needs verification_type %q or %q, because versions are looked up in the signed checksum file",
			latest.Wildcard, ChecksumSigned, ChecksumEmbedded)
	}

	if iso.VerificationType == None || iso.VerificationType == "" {
		return
	}
	required("gpg_key_url", iso.GPGKeyURL)
	if iso.GPGFingerprint != "" {
		// 20 bytes for v4 keys, 32 bytes for v6 keys.
		if b, err := hex.DecodeString(iso.GPGFingerprint); err != nil || (len(b) != 20 && len(b) != 32) {
			fail("gpg_fingerprint must be a full fingerprint of 40 or 64 hexadecimal digits")
		}
	} else if strings.HasPrefix(strings.ToLower(iso.GPGKeyURL), "http://") {
		fail("gpg_key_url must use https unless gpg_fingerprint is set")
	}
}
