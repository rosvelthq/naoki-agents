package main

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// All host commands in these tests are test-owned executables. No privileged
// command, real fuser, registry, VM, or external network is used.
func ownersSandbox(t *testing.T) string {
	t.Helper()
	isolateLimits(t)
	useInstance(t, "")
	t.Setenv("NAOKI_METALNODE_STATE", filepath.Join(dataDir, "state.json"))
	t.Setenv("NAOKI_FIRECRACKER_JAILER", "0")
	bin := t.TempDir()
	for _, name := range []string{"sudo", "ip", "fuser", "socat", "systemctl"} {
		ownersScript(t, bin, name, "exit 0\n")
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	return bin
}

func ownersScript(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nset -eu\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func ownersWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// FIFO rendezvous force an external command interleaving without timing sleeps.
// RDWR keeps opens nonblocking; cleanup closes a timed-out read too.
func ownersFIFO(t *testing.T) *os.File {
	t.Helper()
	path := filepath.Join(t.TempDir(), "barrier")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func ownersAwait(t *testing.T, f io.Reader) {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		var b [1]byte
		_, err := io.ReadFull(f, b[:])
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("audit fixture did not reach the rendezvous")
	}
}

func ownersResult(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("audit fixture did not finish")
		return nil
	}
}

func ownersChild(t *testing.T) (*exec.Cmd, func() error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", "printf x; read -r line")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	waited := false
	t.Cleanup(func() {
		cancel()
		_ = stdin.Close()
		if !waited && cmd.ProcessState == nil {
			_ = cmd.Wait()
		}
	})
	ownersAwait(t, out)
	return cmd, func() error {
		_, _ = io.WriteString(stdin, "finish\n")
		waited = true
		return cmd.Wait()
	}
}
