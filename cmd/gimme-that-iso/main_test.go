package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExitCodes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ok.iso" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte("content"))
	}))
	defer srv.Close()

	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	iso := `{"isos":[{"name":"x","url":"%s/%s","verification_type":"none"}]}`
	good := write("good.json", fmt.Sprintf(iso, srv.URL, "ok.iso"))
	missing := write("missing.json", fmt.Sprintf(iso, srv.URL, "missing.iso"))
	unverified := write("unverified.json", fmt.Sprintf(`{"isos":[{"name":"x","url":"%s/ok.iso"}]}`, srv.URL))

	for _, tt := range []struct {
		name string
		args []string
		want int
	}{
		{"success", []string{"--config", good}, exitOK},
		{"failed download", []string{"--config", missing}, exitFailed},
		{"no verification configured", []string{"--config", unverified}, exitUsage},
		{"no configuration", []string{"--config", filepath.Join(dir, "absent.json")}, exitUsage},
		{"no workers", []string{"--config", good, "--workers", "0"}, exitUsage},
		{"unknown flag", []string{"--nope"}, exitUsage},
		{"stray argument", []string{"--config", good, "extra"}, exitUsage},
		{"help", []string{"--help"}, exitOK},
	} {
		t.Run(tt.name, func(t *testing.T) {
			args := append([]string{"--download-dir", filepath.Join(dir, "downloads")}, tt.args...)
			if got := run(t.Context(), args, io.Discard, t.Output()); got != tt.want {
				t.Errorf("exit code = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestVersion(t *testing.T) {
	var out strings.Builder
	if code := run(t.Context(), []string{"--version"}, &out, io.Discard); code != exitOK || !strings.HasPrefix(out.String(), "gimme-that-iso ") {
		t.Errorf("exit code = %d, output = %q", code, out.String())
	}
}
