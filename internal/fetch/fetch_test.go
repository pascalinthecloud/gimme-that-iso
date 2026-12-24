package fetch

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func serve(t *testing.T, h http.HandlerFunc) string {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestToFile(t *testing.T) {
	const content = "new content"
	for name, h := range map[string]http.HandlerFunc{
		"known size": func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(content)) },
		"unknown size": func(w http.ResponseWriter, _ *http.Request) {
			w.(http.Flusher).Flush()
			_, _ = w.Write([]byte(content))
		},
	} {
		t.Run(name, func(t *testing.T) {
			dest := filepath.Join(t.TempDir(), "file")
			// Longer than the new content, so leftovers would show.
			if err := os.WriteFile(dest, []byte(strings.Repeat("old", 100)), 0o600); err != nil {
				t.Fatal(err)
			}
			n, err := New("test").ToFile(t.Context(), serve(t, h), dest, func(Progress) {})
			if err != nil || n != int64(len(content)) {
				t.Fatalf("ToFile() = %d, %v", n, err)
			}
			if got, _ := os.ReadFile(dest); string(got) != content {
				t.Errorf("content = %q", got)
			}
		})
	}
}

func TestTruncatedDownloadFails(t *testing.T) {
	url := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "1000")
		_, _ = w.Write([]byte("partial"))
	})
	if _, err := New("test").ToFile(t.Context(), url, filepath.Join(t.TempDir(), "f"), func(Progress) {}); err == nil {
		t.Error("a truncated download succeeded")
	}
}

func TestStalledDownloadFails(t *testing.T) {
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000")
		_, _ = w.Write([]byte("partial"))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	c := New("test")
	c.stallTimeout = 100 * time.Millisecond
	c.progressInterval = 10 * time.Millisecond

	var last atomic.Pointer[Progress]
	_, err := c.ToFile(t.Context(), url, filepath.Join(t.TempDir(), "f"), func(p Progress) { last.Store(&p) })
	if err == nil || !strings.Contains(err.Error(), "no data received") {
		t.Errorf("error = %v", err)
	}
	if p := last.Load(); p == nil || p.Done != 7 || p.Total != 1000 {
		t.Errorf("last progress = %+v", p)
	}
}

func TestCancel(t *testing.T) {
	url := serve(t, func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	ctx, cancel := context.WithTimeoutCause(t.Context(), 50*time.Millisecond, errors.New("stop"))
	defer cancel()
	if _, err := New("test").Bytes(ctx, url); err == nil || !strings.Contains(err.Error(), "stop") {
		t.Errorf("error = %v", err)
	}
}

func TestBytes(t *testing.T) {
	var agent atomic.Value
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		agent.Store(r.UserAgent())
		switch r.URL.Path {
		case "/ok":
			_, _ = w.Write([]byte("ok"))
		case "/huge":
			_, _ = w.Write(make([]byte, maxMetadataSize+1))
		default:
			http.NotFound(w, r)
		}
	})
	c := New("test/1")
	if got, err := c.Bytes(t.Context(), url+"/ok"); err != nil || string(got) != "ok" {
		t.Errorf("Bytes() = %q, %v", got, err)
	}
	if agent.Load() != "test/1" {
		t.Errorf("user agent = %q", agent.Load())
	}
	for path, want := range map[string]string{"/huge": "larger than", "/missing": "404"} {
		if _, err := c.Bytes(t.Context(), url+path); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error = %v, want it to contain %q", path, err, want)
		}
	}
}
