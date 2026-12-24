package runner

import (
	"crypto/sha256"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/pascalinthecloud/gimme-that-iso/internal/config"
	"github.com/pascalinthecloud/gimme-that-iso/internal/fetch"
	"github.com/pascalinthecloud/gimme-that-iso/internal/pgptest"
)

// mirror serves files from memory and counts requests.
type mirror struct {
	t     *testing.T
	url   string
	key   *pgptest.Key
	dir   string
	mu    sync.Mutex
	files map[string][]byte
	hits  map[string]int
}

func newMirror(t *testing.T) *mirror {
	m := &mirror{t: t, key: pgptest.NewKey(t), dir: t.TempDir(), files: map[string][]byte{}, hits: map[string]int{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		defer m.mu.Unlock()
		name := strings.TrimPrefix(r.URL.Path, "/")
		m.hits[name]++
		data, ok := m.files[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	m.url = srv.URL
	m.files["key"] = m.key.ArmoredPublic()
	return m
}

func sum(content string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(content))) }

// publish serves content as name and lists it in a signed SUMS file.
func (m *mirror) publish(name, content string) {
	m.files[name] = []byte(content)
	m.files["SUMS"] = append(m.files["SUMS"], fmt.Sprintf("%s *%s\n", sum(content), name)...)
	m.files["SUMS.sig"] = m.key.Sign(m.files["SUMS"])
}

func (m *mirror) iso(file string) config.ISO {
	return config.ISO{
		Name: file, URL: m.url + "/" + file, VerificationType: config.ChecksumSigned,
		ChecksumFileURL: m.url + "/SUMS", SignatureURL: m.url + "/SUMS.sig",
		GPGKeyURL: m.url + "/key", GPGFingerprint: m.key.Fingerprint(),
	}
}

func (m *mirror) run(isos ...config.ISO) []Result {
	return Run(m.t.Context(), isos, Options{
		Dir: m.dir, Workers: 2, Client: fetch.New("test"), Log: log.New(m.t.Output(), "", 0),
	})
}

func (m *mirror) wantStatus(r Result, want Status) {
	m.t.Helper()
	if r.Status != want || (r.Err != nil) != (want == Failed) {
		m.t.Fatalf("status = %q, err = %v; want %q", r.Status, r.Err, want)
	}
}

// wantFiles checks the complete content of the download directory.
func (m *mirror) wantFiles(want map[string]string) {
	m.t.Helper()
	entries, err := os.ReadDir(m.dir)
	if err != nil {
		m.t.Fatal(err)
	}
	got := map[string]string{}
	for _, e := range entries {
		data, _ := os.ReadFile(filepath.Join(m.dir, e.Name()))
		got[e.Name()] = string(data)
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		m.t.Errorf("files = %v, want %v", got, want)
	}
}

func TestDownloadThenUpToDate(t *testing.T) {
	m := newMirror(t)
	m.publish("a.iso", "content")

	r := m.run(m.iso("a.iso"))[0]
	m.wantStatus(r, Downloaded)
	if !r.Verified || r.Size != 7 {
		t.Errorf("result = %+v", r)
	}
	m.wantFiles(map[string]string{"a.iso": "content"})

	m.wantStatus(m.run(m.iso("a.iso"))[0], UpToDate)
	if m.hits["a.iso"] != 1 {
		t.Errorf("a.iso was requested %d times", m.hits["a.iso"])
	}
}

func TestLatestVersion(t *testing.T) {
	m := newMirror(t)
	m.publish("a-1.9.iso", "old")
	m.publish("a-1.10.iso", "new")
	r := m.run(m.iso("a-*.iso"))[0]
	m.wantStatus(r, Downloaded)
	if r.File != "a-1.10.iso" {
		t.Errorf("file = %q", r.File)
	}
	m.wantFiles(map[string]string{"a-1.10.iso": "new"})
}

func TestReplacesOutdatedFile(t *testing.T) {
	m := newMirror(t)
	m.publish("a.iso", "new")
	if err := os.WriteFile(filepath.Join(m.dir, "a.iso"), []byte("something older"), 0o600); err != nil {
		t.Fatal(err)
	}
	m.wantStatus(m.run(m.iso("a.iso"))[0], Downloaded)
	m.wantFiles(map[string]string{"a.iso": "new"})
}

func TestRejectedDownloadKeepsExistingFile(t *testing.T) {
	m := newMirror(t)
	m.publish("a.iso", "content")
	m.files["a.iso"] = []byte("tampered")
	if err := os.WriteFile(filepath.Join(m.dir, "a.iso"), []byte("previous"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := m.run(m.iso("a.iso"))[0]
	m.wantStatus(r, Failed)
	if r.Verified || !strings.Contains(r.Err.Error(), "checksum mismatch") {
		t.Errorf("result = %+v", r)
	}
	m.wantFiles(map[string]string{"a.iso": "previous"})
}

func TestBadMetadataPreventsDownload(t *testing.T) {
	for name, breakIt := range map[string]func(*mirror){
		"tampered checksums": func(m *mirror) { m.files["SUMS"] = append(m.files["SUMS"], '\n') },
		"signed by another key": func(m *mirror) {
			m.files["SUMS.sig"] = pgptest.NewKey(m.t).Sign(m.files["SUMS"])
		},
		"another key served": func(m *mirror) { m.files["key"] = pgptest.NewKey(m.t).Public() },
		"missing signature":  func(m *mirror) { delete(m.files, "SUMS.sig") },
		"unlisted file": func(m *mirror) {
			m.files["SUMS"] = nil
			m.publish("b.iso", "other")
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMirror(t)
			m.publish("a.iso", "content")
			breakIt(m)
			m.wantStatus(m.run(m.iso("a.iso"))[0], Failed)
			if m.hits["a.iso"] != 0 {
				t.Error("the ISO was downloaded anyway")
			}
			m.wantFiles(nil)
		})
	}
}

func TestChecksumEmbedded(t *testing.T) {
	m := newMirror(t)
	m.files["good.iso"], m.files["evil.iso"] = []byte("good"), []byte("evil")
	signed := m.key.Clearsign(fmt.Sprintf("# comment\nSHA256 (good.iso) = %s\n", sum("good")))
	// Checksums outside the signed message must be ignored.
	m.files["SUMS"] = append(fmt.Appendf(nil, "Hash: SHA256\nSHA256 (evil.iso) = %s\n-----x\n", sum("evil")), signed...)

	var isos []config.ISO
	for _, name := range []string{"good.iso", "evil.iso"} {
		iso := m.iso(name)
		iso.VerificationType, iso.SignatureURL = config.ChecksumEmbedded, ""
		isos = append(isos, iso)
	}
	results := m.run(isos...)
	m.wantStatus(results[0], Downloaded)
	m.wantStatus(results[1], Failed)
	m.wantFiles(map[string]string{"good.iso": "good"})
}

func TestISOSigned(t *testing.T) {
	m := newMirror(t)
	m.files["a.iso"] = []byte("content")
	m.files["a.iso.asc"] = m.key.Sign(m.files["a.iso"])
	m.files["a.iso.sha256"] = []byte(sum("content") + "  a.iso\n")
	iso := m.iso("a.iso")
	iso.VerificationType, iso.SignatureURL, iso.ChecksumFileURL = config.ISOSigned, m.url+"/a.iso.asc", ""

	m.wantStatus(m.run(iso)[0], Downloaded)
	m.wantStatus(m.run(iso)[0], UpToDate)

	iso.ChecksumFileURL = m.url + "/a.iso.sha256"
	m.wantStatus(m.run(iso)[0], UpToDate)

	// A matching checksum does not make up for a bad signature.
	m.files["a.iso"] = []byte("tampered")
	m.files["a.iso.sha256"] = []byte(sum("tampered") + "  a.iso\n")
	m.wantStatus(m.run(iso)[0], Failed)
	m.wantFiles(map[string]string{"a.iso": "content"})
}

func TestUnverified(t *testing.T) {
	m := newMirror(t)
	m.files["a.iso"] = []byte("content")
	r := m.run(config.ISO{Name: "a", URL: m.url + "/a.iso", VerificationType: config.None})[0]
	m.wantStatus(r, Downloaded)
	if r.Verified {
		t.Error("an unverified download was reported as verified")
	}
}

func TestResultsKeepOrderAndFilesAreExclusive(t *testing.T) {
	m := newMirror(t)
	m.publish("a-1.iso", "a")
	m.publish("b.iso", "b")
	results := m.run(m.iso("b.iso"), m.iso("missing.iso"), m.iso("a-1.iso"), m.iso("a-*.iso"))
	m.wantStatus(results[0], Downloaded)
	m.wantStatus(results[1], Failed)
	if a, b := results[2].Status, results[3].Status; (a == Failed) == (b == Failed) {
		t.Errorf("statuses for the same file = %q, %q; want exactly one failure", a, b)
	}
	m.wantFiles(map[string]string{"a-1.iso": "a", "b.iso": "b"})
}
