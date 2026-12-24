// Package fetch downloads files over HTTP.
package fetch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

const (
	connectTimeout = 30 * time.Second
	// defaultStallTimeout aborts a transfer that stops making progress. There is
	// no overall limit, since large ISOs can take hours on slow connections.
	defaultStallTimeout     = 2 * time.Minute
	defaultProgressInterval = 5 * time.Second
	// maxMetadataSize bounds keys, signatures and checksum files, which are held in memory.
	maxMetadataSize = 10 << 20
)

// Client downloads files. It is safe for concurrent use.
type Client struct {
	http             *http.Client
	userAgent        string
	stallTimeout     time.Duration
	progressInterval time.Duration
}

// Progress describes a running download. Total is -1 if the size is unknown.
type Progress struct {
	Done, Total int64
	Elapsed     time.Duration
}

// New returns a Client that honours the standard proxy environment variables.
func New(userAgent string) *Client {
	return &Client{
		http: &http.Client{Transport: &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			DialContext:         (&net.Dialer{Timeout: connectTimeout}).DialContext,
			TLSHandshakeTimeout: connectTimeout,
			ForceAttemptHTTP2:   true,
			// Checksums cover the exact bytes on the server.
			DisableCompression: true,
		}},
		userAgent:        userAgent,
		stallTimeout:     defaultStallTimeout,
		progressInterval: defaultProgressInterval,
	}
}

// Bytes downloads a small file into memory.
func (c *Client) Bytes(ctx context.Context, url string) ([]byte, error) {
	var data []byte
	err := c.get(ctx, url, func(body io.Reader, _ int64) error {
		var err error
		data, err = io.ReadAll(io.LimitReader(body, maxMetadataSize+1))
		if err == nil && len(data) > maxMetadataSize {
			err = fmt.Errorf("larger than the limit of %d bytes", maxMetadataSize)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return data, nil
}

// ToFile downloads url to filePath, replacing any existing content, and returns
// the number of bytes written. report is called periodically until it returns.
func (c *Client) ToFile(ctx context.Context, url, filePath string, report func(Progress)) (int64, error) {
	var written int64
	err := c.get(ctx, url, func(body io.Reader, size int64) (err error) {
		f, err := os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, f.Close()) }()

		counter := &countingReader{r: body}
		stop := c.reportProgress(counter, size, report)
		defer stop()

		written, err = io.Copy(f, counter)
		return err
	})
	return written, err
}

// get requests url and passes the body to use, aborting if the transfer stalls.
func (c *Client) get(ctx context.Context, url string, use func(body io.Reader, size int64) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	watchdog := time.AfterFunc(c.stallTimeout, func() {
		cancel(fmt.Errorf("no data received for %s", c.stallTimeout))
	})
	defer watchdog.Stop()

	fail := func(err error) error {
		// The cause explains a cancelled request better than the resulting I/O error.
		if cause := context.Cause(ctx); cause != nil {
			err = cause
		}
		return fmt.Errorf("download %s: %w", url, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fail(err)
	}
	req.Header.Set("User-Agent", c.userAgent)

	resp, err := c.http.Do(req)
	if err != nil {
		return fail(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fail(fmt.Errorf("unexpected status %s", resp.Status))
	}

	body := readerFunc(func(p []byte) (int, error) {
		n, err := resp.Body.Read(p)
		if n > 0 {
			watchdog.Reset(c.stallTimeout)
		}
		return n, err
	})
	if err := use(body, resp.ContentLength); err != nil {
		return fail(err)
	}
	return nil
}

// reportProgress calls report periodically until the returned function is called.
func (c *Client) reportProgress(counter *countingReader, total int64, report func(Progress)) (stop func()) {
	start := time.Now()
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		ticker := time.NewTicker(c.progressInterval)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				report(Progress{Done: counter.n.Load(), Total: total, Elapsed: time.Since(start)})
			}
		}
	})
	return func() {
		close(done)
		wg.Wait()
	}
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

type countingReader struct {
	r io.Reader
	n atomic.Int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n.Add(int64(n))
	return n, err
}
