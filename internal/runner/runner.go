// Package runner downloads and verifies the configured ISOs.
package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/pascalinthecloud/gimme-that-iso/internal/config"
	"github.com/pascalinthecloud/gimme-that-iso/internal/fetch"
	"github.com/pascalinthecloud/gimme-that-iso/internal/format"
	"github.com/pascalinthecloud/gimme-that-iso/internal/latest"
	"github.com/pascalinthecloud/gimme-that-iso/internal/verify"
)

// Status is the outcome of a job.
type Status string

const (
	// Downloaded means a new file was stored.
	Downloaded Status = "downloaded"
	// UpToDate means the existing file already verified, so nothing was downloaded.
	UpToDate Status = "up to date"
	// Failed means no new file was stored. An existing file is left untouched.
	Failed Status = "failed"
)

// Result describes the outcome for one ISO.
type Result struct {
	Name     string
	File     string // empty if the job failed before the file name was known
	Status   Status
	Verified bool
	Size     int64
	Download time.Duration
	Verify   time.Duration
	Err      error
}

// Options configures Run.
type Options struct {
	Dir     string
	Workers int
	Client  *fetch.Client
	Log     *log.Logger
}

// Run processes all ISOs and returns one result per ISO, in the same order.
func Run(ctx context.Context, isos []config.ISO, opts Options) []Result {
	r := &runner{Options: opts, claimed: make(map[string]string)}
	results := make([]Result, len(isos))
	jobs := make(chan int)

	var wg sync.WaitGroup
	for worker := 1; worker <= min(opts.Workers, len(isos)); worker++ {
		wg.Go(func() {
			for i := range jobs {
				results[i] = r.process(ctx, worker, isos[i])
			}
		})
	}
	for i := range isos {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return results
}

type runner struct {
	Options

	mu      sync.Mutex
	claimed map[string]string // file name to the name of the ISO that writes it
}

// job is the state of one ISO while it is being processed.
type job struct {
	*runner
	iso    config.ISO
	prefix string
	result Result
}

func (r *runner) process(ctx context.Context, worker int, iso config.ISO) Result {
	j := &job{
		runner: r,
		iso:    iso,
		prefix: fmt.Sprintf("[Worker %d] [%s] ", worker, iso.Name),
		result: Result{Name: iso.Name},
	}
	if err := j.run(ctx); err != nil {
		j.result.Status, j.result.Err = Failed, err
		j.logf("ERROR: %v", err)
	}
	return j.result
}

func (j *job) logf(format string, args ...any) {
	j.Log.Print(j.prefix + fmt.Sprintf(format, args...))
}

func (j *job) run(ctx context.Context) error {
	j.logf("Processing job.")
	src, err := j.resolve(ctx)
	if err != nil {
		return err
	}
	j.result.File = src.fileName
	if err := j.claim(src.fileName); err != nil {
		return err
	}

	dest := filepath.Join(j.Dir, src.fileName)
	verified := j.iso.VerificationType != config.None
	if verified {
		current, err := j.isCurrent(ctx, src, dest)
		if err != nil {
			return err
		}
		if current {
			j.logf("%s is up to date.", src.fileName)
			j.result.Status, j.result.Verified = UpToDate, true
			return nil
		}
	}

	// The final name only ever refers to a complete file that passed verification.
	part := dest + ".part"
	defer func() { _ = os.Remove(part) }()
	if err := j.download(ctx, src, part); err != nil {
		return err
	}
	if verified {
		j.logf("Verifying %s...", src.fileName)
		if err := j.verify(ctx, src, part); err != nil {
			return fmt.Errorf("verification failed: %w", err)
		}
		j.logf("Successfully verified.")
	} else {
		j.logf("WARNING: Verification is disabled for this ISO.")
	}
	if err := os.Rename(part, dest); err != nil {
		return err
	}
	j.result.Status, j.result.Verified = Downloaded, verified
	return nil
}

// claim prevents two ISOs from writing the same file at the same time.
func (j *job) claim(fileName string) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if owner, ok := j.claimed[fileName]; ok {
		return fmt.Errorf("%s is already handled by %q", fileName, owner)
	}
	j.claimed[fileName] = j.iso.Name
	return nil
}

func (j *job) isCurrent(ctx context.Context, src *source, dest string) (bool, error) {
	info, err := os.Stat(dest)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	j.logf("Checking existing file %s...", src.fileName)
	if err := j.verify(ctx, src, dest); err != nil {
		if ctx.Err() != nil {
			return false, context.Cause(ctx)
		}
		j.logf("Existing file does not verify and will be replaced: %v", err)
		return false, nil
	}
	j.result.Size = info.Size()
	return true, nil
}

func (j *job) download(ctx context.Context, src *source, dest string) error {
	j.logf("Downloading %s", src.url)
	start := time.Now()
	size, err := j.Client.ToFile(ctx, src.url, dest, func(p fetch.Progress) {
		j.logf("Progress: %s", describe(p))
	})
	j.result.Size, j.result.Download = size, time.Since(start)
	if err != nil {
		return err
	}
	j.logf("Download complete (%s).", format.Bytes(size))
	return nil
}

func describe(p fetch.Progress) string {
	speed := format.Speed(p.Done, p.Elapsed)
	if p.Total <= 0 || p.Done <= 0 {
		return fmt.Sprintf("%s @ %s", format.Bytes(p.Done), speed)
	}
	eta := time.Duration(float64(p.Elapsed) * float64(p.Total-p.Done) / float64(p.Done))
	return fmt.Sprintf("%d%% (%s / %s) @ %s, ETA: %s",
		p.Done*100/p.Total, format.Bytes(p.Done), format.Bytes(p.Total), speed, format.Duration(eta))
}

func (j *job) verify(ctx context.Context, src *source, filePath string) error {
	start := time.Now()
	defer func() { j.result.Verify += time.Since(start) }()
	return src.verify(ctx, filePath)
}

// source is a file to download together with what is needed to verify it.
type source struct {
	fileName string
	url      string
	checksum verify.Checksum // nil if there is no checksum to compare
	// signature covers the file itself. It is only set for config.ISOSigned.
	signature []byte
	keyring   *verify.Keyring
}

// resolve fetches and authenticates the metadata of an ISO. It runs before the
// download, so that a bad key or signature does not cost gigabytes of traffic.
func (j *job) resolve(ctx context.Context) (*source, error) {
	iso := j.iso
	src := &source{fileName: iso.FileName(), url: iso.URL}
	if iso.VerificationType == config.None {
		return src, nil
	}

	key, err := j.Client.Bytes(ctx, iso.GPGKeyURL)
	if err != nil {
		return nil, err
	}
	keyring, err := verify.LoadKeyring(key, iso.GPGFingerprint)
	if err != nil {
		return nil, err
	}

	var signature, checksumFile []byte
	if iso.SignatureURL != "" && iso.VerificationType != config.ChecksumEmbedded {
		if signature, err = j.Client.Bytes(ctx, iso.SignatureURL); err != nil {
			return nil, err
		}
	}
	if iso.ChecksumFileURL != "" {
		if checksumFile, err = j.Client.Bytes(ctx, iso.ChecksumFileURL); err != nil {
			return nil, err
		}
	}

	switch iso.VerificationType {
	case config.ChecksumSigned:
		err = keyring.VerifyDetached(bytes.NewReader(checksumFile), signature)
	case config.ChecksumEmbedded:
		checksumFile, err = keyring.OpenClearsigned(checksumFile)
	case config.ISOSigned:
		src.signature, src.keyring = signature, keyring
	default:
		err = fmt.Errorf("unknown verification type %q", iso.VerificationType)
	}
	if err != nil {
		return nil, fmt.Errorf("verify checksum file: %w", err)
	}
	if checksumFile == nil {
		return src, nil
	}
	if iso.VerificationType != config.ISOSigned {
		j.logf("Signature of checksum file verified.")
	}

	sums, err := verify.ParseChecksums(checksumFile)
	if err != nil {
		return nil, fmt.Errorf("read checksum file: %w", err)
	}
	if latest.IsPattern(src.fileName) {
		if src.fileName, err = latest.Find(src.fileName, sums.Names()); err != nil {
			return nil, fmt.Errorf("find latest version: %w", err)
		}
		if src.url, err = iso.ResolveURL(src.fileName); err != nil {
			return nil, err
		}
		j.logf("Latest version is %s.", src.fileName)
	}
	var ok bool
	if src.checksum, ok = sums[src.fileName]; !ok {
		return nil, fmt.Errorf("no checksum listed for %s", src.fileName)
	}
	return src, nil
}

func (s *source) verify(ctx context.Context, filePath string) error {
	check := func(fn func(io.Reader) error) error {
		f, err := os.Open(filePath)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		return fn(contextReader{ctx, f})
	}

	if s.checksum == nil && s.signature == nil {
		return errors.New("nothing to verify against")
	}
	if s.checksum != nil {
		if err := check(s.checksum.Check); err != nil {
			return err
		}
	}
	if s.signature != nil {
		return check(func(r io.Reader) error { return s.keyring.VerifyDetached(r, s.signature) })
	}
	return nil
}
