package main

import (
	"log"
	"os/exec"
	"strings"
	"sync"
	"time"
	"unicode"
)

const guestConsoleBytes = 64 << 10

// Guest-controlled output stays in RAM. Snapshot sanitizes and logging quotes
// it so serial output cannot inject terminal controls or additional log records.
type guestConsole struct {
	mu         sync.Mutex
	data       [guestConsoleBytes]byte
	next, size int
}

func (c *guestConsole) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := len(p)
	if len(p) > len(c.data) {
		p = p[len(p)-len(c.data):]
	}
	for _, b := range p {
		c.data[c.next] = b
		c.next = (c.next + 1) % len(c.data)
	}
	c.size = min(len(c.data), c.size+len(p))
	return n, nil
}

func (c *guestConsole) tail(limit int) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	raw := make([]byte, c.size)
	start := (c.next - c.size + len(c.data)) % len(c.data)
	n := copy(raw, c.data[start:])
	copy(raw[n:], c.data[:c.size-n])
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, strings.ToValidUTF8(string(raw), ""))
	if len(clean) > limit {
		clean = strings.ToValidUTF8(clean[len(clean)-limit:], "")
	}
	return clean
}

func (c *guestConsole) logFailure(id string) {
	log.Printf("VM %s boot failure: guest console (untrusted)=%q", id, c.tail(4<<10))
}

// cmd.Wait must drain os/exec's bounded-memory output copier as well as reap
// the process. The watcher takes ownership immediately after launch.
var launchedVMMs sync.Map

func startCapturedVMM(cmd *exec.Cmd, console *guestConsole) (int, error) {
	cmd.Stdout, cmd.Stderr = console, console
	cmd.WaitDelay = time.Second
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	launchedVMMs.Store(cmd.Process.Pid, cmd)
	return cmd.Process.Pid, nil
}
