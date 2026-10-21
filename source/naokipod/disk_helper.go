package main

import (
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"sync/atomic"
	"time"
)

// This mux is selected only by the trusted helper's init. Ordinary nkpod never
// registers the endpoint, and helper mode never registers exec, PTY or tools.
func diskHelperMux() *http.ServeMux { return newDiskHelperMux(exec.CommandContext) }

func newDiskHelperMux(command func(context.Context, string, ...string) *exec.Cmd) *http.ServeMux {
	mux := http.NewServeMux()
	var used atomic.Bool
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "disk-helper-v1") })
	mux.HandleFunc("POST /disk", func(w http.ResponseWriter, r *http.Request) {
		if !used.CompareAndSwap(false, true) {
			http.Error(w, "helper already used", http.StatusConflict)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Minute)
		defer cancel()
		cmd := command(ctx, "/usr/local/bin/nknode", "disk-worker")
		configureExecCancel(cmd)
		cmd.Env = []string{"PATH=" + defaultPath, "TMPDIR=/work"}
		cmd.Stdin = http.MaxBytesReader(w, r.Body, (64<<30)+(8<<20))
		// Worker produces no output until processing succeeds. Flush to avoid Go's
		// small-response buffer delaying a long stream. The host requires both the
		// final frame and EOF; a killed worker's partial stream is never installed.
		cmd.Stdout = helperWriter{w}
		cmd.Stderr = &helperDiagnostics{}
		if err := cmd.Run(); err != nil {
			// Do not expose runtime variables or image-controlled diagnostics.
			http.Error(w, "disk worker failed", http.StatusInternalServerError)
		}
	})
	return mux
}

type helperWriter struct{ http.ResponseWriter }

func (w helperWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
	return n, err
}

// Drain without retaining or logging possible secrets from filesystem tools.
type helperDiagnostics struct{}

func (*helperDiagnostics) Write(p []byte) (int, error) { return len(p), nil }
