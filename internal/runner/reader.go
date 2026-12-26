package runner

import (
	"context"
	"io"
)

// contextReader stops reading once its context is cancelled, so that hashing a
// large file does not delay shutdown.
type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (c contextReader) Read(p []byte) (int, error) {
	if c.ctx.Err() != nil {
		return 0, context.Cause(c.ctx)
	}
	return c.r.Read(p)
}
