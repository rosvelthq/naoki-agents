package main

import (
	"bytes"
	"context"
	"log"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"
)

func TestGuestConsoleBoundedAndSanitized(t *testing.T) {
	c := &guestConsole{}
	c.Write([]byte(strings.Repeat("a", guestConsoleBytes*2)))
	c.Write([]byte("\x00\x1b\x7f\u0085\rEND\n\t"))
	tail := c.tail(guestConsoleBytes)
	if c.size != guestConsoleBytes || len(tail) > guestConsoleBytes || !strings.HasSuffix(tail, "END\n\t") {
		t.Fatal(c.size, len(tail))
	}
	for _, r := range tail {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			t.Fatalf("control %U", r)
		}
	}
	if len(c.tail(4096)) > 4096 {
		t.Fatal("log limit")
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 100 {
				c.Write([]byte("concurrent"))
				c.tail(4096)
			}
		})
	}
	wg.Wait()
}

func TestGuestConsoleCapturesFailFastExit(t *testing.T) {
	c := &guestConsole{}
	cmd := exec.Command("/bin/sh", "-c", "printf 'boot failed\\033\\r\\n'; printf 'jailer failed' >&2; exit 1")
	pid, err := startCapturedVMM(cmd, c)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	exited := watchVMM(ctx, pid, cancel)
	<-ctx.Done()
	if err := vmmBootError(exited, ctx.Err()); !strings.Contains(err.Error(), "VMM exited") {
		t.Fatal(err)
	}
	if err := stopFirecracker(pid); err != nil {
		t.Fatal(err)
	}
	if tail := c.tail(4096); !strings.Contains(tail, "boot failed") || !strings.Contains(tail, "jailer failed") {
		t.Fatal(tail)
	}
	var out bytes.Buffer
	old := log.Writer()
	log.SetOutput(&out)
	defer log.SetOutput(old)
	c.logFailure("job/vm")
	if !strings.Contains(out.String(), "VM job/vm boot failure") || strings.Contains(out.String(), "\x1b") || strings.Count(out.String(), "\n") != 1 {
		t.Fatal(out.String())
	}
}
