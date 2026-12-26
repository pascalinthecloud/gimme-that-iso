// Command gimme-that-iso downloads Linux ISOs and verifies their authenticity.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/pascalinthecloud/gimme-that-iso/internal/config"
	"github.com/pascalinthecloud/gimme-that-iso/internal/fetch"
	"github.com/pascalinthecloud/gimme-that-iso/internal/runner"
	"github.com/pascalinthecloud/gimme-that-iso/internal/ui"
)

const (
	exitOK     = 0
	exitFailed = 1 // at least one ISO failed
	exitUsage  = 2 // invalid flags or configuration
)

// version is set at build time by the release process.
var version = ""

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// Restore the default behaviour after the first signal, so a second one quits immediately.
	context.AfterFunc(ctx, stop)
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("gimme-that-iso", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "isos.json", "path to the configuration file")
	downloadDir := flags.String("download-dir", "downloads", "directory to save ISOs in")
	workers := flags.Int("workers", 4, "number of concurrent downloads")
	showVersion := flags.Bool("version", false, "print the version and exit")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}

	logger := log.New(stderr, "", log.LstdFlags)
	switch {
	case *showVersion:
		_, _ = fmt.Fprintln(stdout, "gimme-that-iso", buildVersion())
		return exitOK
	case flags.NArg() > 0:
		logger.Printf("Unexpected argument: %s", flags.Arg(0))
		return exitUsage
	case *workers < 1:
		logger.Print("--workers must be at least 1")
		return exitUsage
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		logger.Printf("Error loading configuration: %v", err)
		return exitUsage
	}
	if err := os.MkdirAll(*downloadDir, 0o755); err != nil {
		logger.Printf("Failed to create download directory: %v", err)
		return exitUsage
	}

	ui.PrintBanner(stdout)
	logger.Printf("gimme-that-iso %s starting: %d ISOs, up to %d at a time", buildVersion(), len(cfg.ISOs), *workers)

	start := time.Now()
	results := runner.Run(ctx, cfg.ISOs, runner.Options{
		Dir:     *downloadDir,
		Workers: *workers,
		Client:  fetch.New("gimme-that-iso/" + buildVersion()),
		Log:     logger,
	})
	if err := ui.PrintSummary(stdout, results, time.Since(start)); err != nil {
		logger.Printf("Failed to print summary: %v", err)
	}

	for _, r := range results {
		if r.Status == runner.Failed {
			return exitFailed
		}
	}
	return exitOK
}

// buildVersion falls back to the module version, which is set by "go install".
func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}
