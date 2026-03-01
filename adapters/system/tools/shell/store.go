package shell

import (
	"bytes"
	"os/exec"
	"sync"
	"time"
)

const (
	defaultBashTimeoutMs     = 30000
	maxBackgroundOutputBytes = 512 * 1024
)

// bgProc holds a background process and its output buffer.
type bgProc struct {
	cmd       *exec.Cmd
	output    *cappedBuffer
	startedAt time.Time
	mu        sync.Mutex
	done      bool
	exitCode  int
}

// cappedBuffer is a bytes.Buffer that discards oldest data when over capacity.
type cappedBuffer struct {
	buf    bytes.Buffer
	maxLen int
	mu     sync.Mutex
}

func newCappedBuffer(maxBytes int) *cappedBuffer {
	return &cappedBuffer{maxLen: maxBytes}
}

func (c *cappedBuffer) Write(p []byte) (n int, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n, err = c.buf.Write(p)
	if c.buf.Len() > c.maxLen {
		over := c.buf.Len() - c.maxLen
		c.buf.Next(over)
	}
	return n, err
}

func (c *cappedBuffer) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.buf.String()
}

var (
	backgroundProcs   = make(map[int]*bgProc)
	backgroundProcsMu sync.RWMutex
)
