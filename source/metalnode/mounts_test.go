package main

import (
	"os"
	"path/filepath"
	"testing"

	"naokiagents/services/ecosystem"
)

func TestResolveEphemeralMounts_DefaultsWorkspace(t *testing.T) {
	got := resolveEphemeralMounts(nil)
	if len(got) != 1 || got[0].Path != "/workspace" || !got[0].Ephemeral {
		t.Fatalf("got %#v", got)
	}
}

func TestResolveEphemeralMounts_PreservesExtras(t *testing.T) {
	got := resolveEphemeralMounts([]ecosystem.WireMount{
		{Path: "/workspace", Ephemeral: true},
		{Path: "/cache", Ephemeral: true},
		{Path: "/ro", Ephemeral: true, ReadOnly: true},
		{Path: "/bind", Ephemeral: false},
	})
	if len(got) != 2 {
		t.Fatalf("len=%d want 2: %#v", len(got), got)
	}
	if got[0].Path != "/workspace" || got[1].Path != "/cache" {
		t.Fatalf("got %#v", got)
	}
}

func TestCreateEmptyExt4(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "vol.ext4")
	if err := createEmptyExt4(path, 64); err != nil {
		t.Skipf("createEmptyExt4 unavailable here: %v", err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Size() == 0 {
		t.Fatal("empty file")
	}
}
