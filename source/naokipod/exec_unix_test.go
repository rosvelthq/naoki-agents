//go:build !windows

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"naokiagents/services/ecosystem"
)

func TestHandleExec_CancelKillsProcessGroup(t *testing.T) {
	pidFile := t.TempDir() + "/sleep.pid"
	body, err := json.Marshal(ecosystem.WirePodExecRequest{
		Argv: []string{"/bin/sh", "-c", fmt.Sprintf("sleep 30 & echo $! > %q; wait", pidFile)},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req := httptest.NewRequest(http.MethodPost, "/exec", bytes.NewReader(body)).WithContext(ctx)
	w := httptest.NewRecorder()
	go func() {
		time.Sleep(200 * time.Millisecond)
		cancel()
	}()

	start := time.Now()
	handleExec(w, req)
	// Killing only the shell leaves sleep holding the output, and the exec
	// would wait out its 30s.
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("exec returned after %s; the process group was not killed", took)
	}

	pidText, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(pidText)))
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		if err := syscall.Kill(pid, 0); err != nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("process %d is still running", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestHandleExec_ShortCommandReturnsResult(t *testing.T) {
	body, err := json.Marshal(ecosystem.WirePodExecRequest{
		Argv: []string{"/bin/sh", "-c", "echo hi"},
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/exec", bytes.NewReader(body))
	w := httptest.NewRecorder()

	handleExec(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	var got ecosystem.WireExecResult
	if err := json.NewDecoder(w.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.ExitCode != 0 {
		t.Fatalf("exit code = %d, want 0", got.ExitCode)
	}
	if got.Stdout != "hi\n" {
		t.Fatalf("stdout = %q, want %q", got.Stdout, "hi\n")
	}
}

// A background child that keeps the output open no longer holds the exec
// past WaitDelay, and the exec still reports the shell's own success.
func TestHandleExec_BackgroundChildHoldingOutputStillSucceeds(t *testing.T) {
	body, err := json.Marshal(ecosystem.WirePodExecRequest{
		Argv: []string{"/bin/sh", "-c", "sleep 20 & echo started"},
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/exec", bytes.NewReader(body))
	w := httptest.NewRecorder()

	start := time.Now()
	handleExec(w, req)

	if took := time.Since(start); took > 15*time.Second {
		t.Fatalf("exec took %s; WaitDelay did not bound it", took)
	}
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body = %q", w.Code, w.Body.String())
	}
	var got ecosystem.WireExecResult
	if err := json.NewDecoder(w.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.ExitCode != 0 || got.Stdout != "started\n" {
		t.Fatalf("got %+v", got)
	}
}
