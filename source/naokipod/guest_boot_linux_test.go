//go:build linux

package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestRemoveInitramfsSkipsOtherDevices(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"lower", "upper", "newroot"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name, "keep"), []byte("keep"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	device := uint64(info.Sys().(*syscall.Stat_t).Dev)
	// Simulate entries on a different device without requiring mount privileges.
	if err := removeInitramfs(dir, device+1); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"lower", "upper", "newroot"} {
		if _, err := os.Stat(filepath.Join(dir, name, "keep")); err != nil {
			t.Fatal(err)
		}
	}
	if err := removeInitramfs(dir, device); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
}

func TestInitMountDirRejectsSymlinks(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	for _, name := range []string{"lower", "upper", "newroot"} {
		link := filepath.Join(dir, name)
		if err := os.Symlink(outside, link); err != nil {
			t.Fatal(err)
		}
		if err := initMountDir(link); err == nil {
			t.Fatalf("accepted symlink %s", link)
		}
		if err := initMountDir(filepath.Join(link, "work")); err == nil {
			t.Fatalf("accepted parent symlink %s", link)
		}
	}
}
