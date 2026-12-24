package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/pascalinthecloud/gimme-that-iso/internal/runner"
)

func TestPrintSummary(t *testing.T) {
	var out strings.Builder
	err := PrintSummary(&out, []runner.Result{
		{Name: "Débian", File: "d.iso", Status: runner.Downloaded, Verified: true, Size: 10 << 20, Download: 2 * time.Second},
		{Name: "Plain", File: "p.iso", Status: runner.Downloaded, Size: 1 << 20, Download: time.Second},
		{Name: "Broken", Status: runner.Failed, Err: errors.New("boom")},
	}, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Débian  downloaded  yes ", "Plain   downloaded  no ", "Broken  failed      no ",
		"5.00 MB/s", "Broken: boom", "2 succeeded, 1 failed, 11.00 MB downloaded in 3s",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("summary lacks %q:\n%s", want, out.String())
		}
	}
}
