package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
)

func TestDiskHelperHasNoWorkloadControlAndIsSingleUse(t *testing.T) {
	mux := newDiskHelperMux(func(ctx context.Context, name string, args ...string) *exec.Cmd {
		if name != "/usr/local/bin/nknode" || len(args) != 1 || args[0] != "disk-worker" {
			t.Fatal("unexpected helper command")
		}
		return exec.CommandContext(ctx, "false")
	})
	for _, path := range []string{"/exec", "/pty", "/tools/list_dir"} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}")))
		if w.Code != http.StatusNotFound {
			t.Fatalf("%s registered", path)
		}
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if w.Code != 200 || w.Body.String() != "disk-helper-v1" {
		t.Fatal("helper health version missing")
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/disk", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatal("GET accepted")
	}
	// The stub worker fails without accessing disks. Even a
	// failed first operation consumes the guest; it must never accept a second.
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/disk", strings.NewReader("invalid")))
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/disk", nil))
	if w.Code != http.StatusConflict {
		t.Fatal("helper reused")
	}
}
