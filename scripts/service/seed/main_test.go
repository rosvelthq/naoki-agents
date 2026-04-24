package main

import (
	"os"
	"strings"
	"testing"

	"naokiagents/scripts/service-seed/internal/registry"
	_ "naokiagents/scripts/service-seed/internal/sets/demo"
)

func TestRun_ListIncludesDemo(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	if err := run([]string{"--list"}, w, os.Stderr); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_ = w.Close()
	buf := make([]byte, 1024)
	n, _ := r.Read(buf)
	out := string(buf[:n])
	if !strings.Contains(out, "demo") {
		t.Fatalf("expected 'demo' in --list output, got %q", out)
	}
}

func TestRun_UnknownSetErrors(t *testing.T) {
	err := run([]string{"nope-does-not-exist"}, os.Stdout, os.Stderr)
	if err == nil {
		t.Fatal("expected error for unknown set, got nil")
	}
	if !strings.Contains(err.Error(), "unknown seed set") {
		t.Fatalf("expected 'unknown seed set' error, got %v", err)
	}
}

func TestRun_MissingArgErrors(t *testing.T) {
	err := run(nil, os.Stdout, os.Stderr)
	if err == nil {
		t.Fatal("expected error when no set name given, got nil")
	}
}

func TestRegistry_DemoRegistered(t *testing.T) {
	if _, ok := registry.Get("demo"); !ok {
		t.Fatal("demo set is not registered")
	}
}
