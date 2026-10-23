package retry

import (
	"context"
	"io"
	"sync"
	"sync/atomic"
	"time"
)

// WithStreamIdleTimeout closes an HTTP response body if no bytes arrive for
// timeout. Closing an HTTP body unblocks a pending Read. Callers must Close the
// returned body to stop the timer. The default allows up to 180s of model thinking.
func WithStreamIdleTimeout(body io.ReadCloser, timeout time.Duration) io.ReadCloser {
	if timeout <= 0 {
		timeout = 210 * time.Second
	}
	b := &idleBody{body: body, timeout: timeout}
	b.timer = time.AfterFunc(timeout, func() {
		b.expired.Store(true)
		b.closeBody()
	})
	return b
}

type idleBody struct {
	body      io.ReadCloser
	timeout   time.Duration
	timer     *time.Timer
	expired   atomic.Bool
	closeOnce sync.Once
	closeErr  error
}

func (b *idleBody) Read(p []byte) (int, error) {
	n, err := b.body.Read(p)
	if b.expired.Load() {
		return n, context.DeadlineExceeded
	}
	if n > 0 {
		b.timer.Reset(b.timeout)
	}
	return n, err
}

func (b *idleBody) closeBody() {
	b.closeOnce.Do(func() { b.closeErr = b.body.Close() })
}

func (b *idleBody) Close() error {
	b.timer.Stop()
	b.closeBody()
	return b.closeErr
}
