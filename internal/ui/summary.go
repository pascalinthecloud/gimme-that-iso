package ui

import (
	"fmt"
	"io"
	"text/tabwriter"
	"time"

	"github.com/pascalinthecloud/gimme-that-iso/internal/format"
	"github.com/pascalinthecloud/gimme-that-iso/internal/runner"
)

// PrintSummary writes a table of all results, followed by any errors and totals.
func PrintSummary(w io.Writer, results []runner.Result, elapsed time.Duration) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "\nISO\tSTATUS\tVERIFIED\tFILE\tSIZE\tDOWNLOAD\tSPEED\tVERIFY")

	var failed int
	var downloaded int64
	for _, r := range results {
		file, size, download, verify, verified := "-", "-", "-", "-", "no"
		if r.File != "" {
			file = r.File
		}
		if r.Verified {
			verified = "yes"
		}
		if r.Size > 0 {
			size = format.Bytes(r.Size)
		}
		if r.Download > 0 {
			download = format.Duration(r.Download)
		}
		if r.Verify > 0 {
			verify = format.Duration(r.Verify)
		}
		switch r.Status {
		case runner.Failed:
			failed++
		case runner.Downloaded:
			downloaded += r.Size
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			r.Name, r.Status, verified, file, size, download, format.Speed(r.Size, r.Download), verify)
	}
	if err := tw.Flush(); err != nil {
		return err
	}

	if failed > 0 {
		_, _ = fmt.Fprintln(w, "\nErrors:")
		for _, r := range results {
			if r.Err != nil {
				_, _ = fmt.Fprintf(w, "  %s: %v\n", r.Name, r.Err)
			}
		}
	}
	_, err := fmt.Fprintf(w, "\n%d succeeded, %d failed, %s downloaded in %s\n",
		len(results)-failed, failed, format.Bytes(downloaded), format.Duration(elapsed))
	return err
}
