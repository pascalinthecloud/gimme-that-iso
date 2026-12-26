package config

import (
	"fmt"
	"strings"
	"testing"
)

const (
	signed = `"signature_url":"https://e.org/SUMS.sig","checksum_file_url":"https://e.org/SUMS","gpg_key_url":"https://e.org/key"`
	fp     = "DF9B 9C49 EAA9 2984 3258  9D76 DA87 E80D 6294 BE9B"
)

func parseISO(fields string) (*Config, error) {
	return Parse(strings.NewReader(fmt.Sprintf(`{"isos":[{"name":"x",%s}]}`, fields)))
}

func TestParseValid(t *testing.T) {
	tests := []struct {
		name, fields string
		want         VerificationType
	}{
		{"explicit", `"url":"https://e.org/a.iso","verification_type":"checksum_signed",` + signed, ChecksumSigned},
		{"infers checksum_signed", `"url":"https://e.org/a.iso",` + signed, ChecksumSigned},
		{"infers iso_signed", `"url":"https://e.org/a.iso","signature_url":"https://e.org/a.iso.asc","checksum_file_url":"https://e.org/a.iso.sha256","gpg_key_url":"https://e.org/key"`, ISOSigned},
		{"wildcard", `"url":"https://e.org/a-*.iso",` + signed, ChecksumSigned},
		{"embedded", `"url":"https://e.org/a.iso","verification_type":"checksum_embedded","checksum_file_url":"https://e.org/SUMS","gpg_key_url":"https://e.org/key"`, ChecksumEmbedded},
		{"none", `"url":"http://e.org/a.iso","verification_type":"none"`, None},
		{"plain http key with fingerprint", `"url":"https://e.org/a.iso","signature_url":"https://e.org/a.sig","gpg_key_url":"http://e.org/key","gpg_fingerprint":"` + fp + `"`, ISOSigned},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := parseISO(tt.fields)
			if err != nil {
				t.Fatal(err)
			}
			if got := cfg.ISOs[0].VerificationType; got != tt.want {
				t.Errorf("VerificationType = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseInvalid(t *testing.T) {
	tests := []struct{ name, fields, want string }{
		{"no verification", `"url":"https://e.org/a.iso"`, "no verification configured"},
		{"misspelled field", `"url":"https://e.org/a.iso","checksum_url":"https://e.org/SUMS"`, "unknown field"},
		{"unknown type", `"url":"https://e.org/a.iso","verification_type":"md5"`, "unknown verification_type"},
		{"none with key", `"url":"https://e.org/a.iso","verification_type":"none","gpg_key_url":"https://e.org/key"`, "cannot be combined"},
		{"missing key", `"url":"https://e.org/a.iso","signature_url":"https://e.org/s","checksum_file_url":"https://e.org/c"`, "gpg_key_url is required"},
		{"missing signature", `"url":"https://e.org/a.iso","verification_type":"checksum_signed","checksum_file_url":"https://e.org/c","gpg_key_url":"https://e.org/k"`, "signature_url is required"},
		{"unauthenticated key", `"url":"https://e.org/a.iso","signature_url":"https://e.org/s","gpg_key_url":"http://e.org/k"`, "must use https"},
		{"short fingerprint", `"url":"https://e.org/a.iso","gpg_fingerprint":"DA87E80D6294BE9B",` + signed, "full fingerprint"},
		{"missing url", signed, "url is required"},
		{"relative url", `"url":"a.iso",` + signed, "absolute http or https"},
		{"directory url", `"url":"https://e.org/dir/",` + signed, "must end in a file name"},
		{"parent directory", `"url":"https://e.org/%2e%2e",` + signed, "must end in a file name"},
		{"backslash", `"url":"https://e.org/..%5Ca.iso",` + signed, "must end in a file name"},
		{"wildcard in directory", `"url":"https://e.org/*/a.iso",` + signed, "only in the file name"},
		{"two wildcards", `"url":"https://e.org/a-*-*.iso",` + signed, "single"},
		{"wildcard without checksums", `"url":"https://e.org/a-*.iso","verification_type":"none"`, "wildcard needs"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := parseISO(tt.fields); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
	for _, doc := range []string{``, `{}`, `{"isos":[]}`, `{"isos":[]} {}`, `[]`} {
		if _, err := Parse(strings.NewReader(doc)); err == nil {
			t.Errorf("Parse(%q) succeeded", doc)
		}
	}
}

func TestResolveURL(t *testing.T) {
	iso := ISO{URL: "https://e.org/dir/a-*.iso?mirror=1"}
	got, err := iso.ResolveURL("a-1.2.iso")
	if want := "https://e.org/dir/a-1.2.iso?mirror=1"; err != nil || got != want {
		t.Errorf("ResolveURL() = %q, %v; want %q", got, err, want)
	}
}

// The example configuration in the repository has to stay valid.
func TestExampleConfig(t *testing.T) {
	cfg, err := Load("../../isos.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, iso := range cfg.ISOs {
		if iso.VerificationType == None || iso.GPGFingerprint == "" {
			t.Errorf("%s: examples must be verified against a pinned key", iso.Name)
		}
	}
}
