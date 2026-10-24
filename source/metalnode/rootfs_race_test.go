package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWithTemplateRootfs_HoldsLockWhileInUse(t *testing.T) {
	dir := t.TempDir()
	old := dataDir
	dataDir = dir
	t.Cleanup(func() { dataDir = old })

	scripts := t.TempDir()
	fake := "#!/usr/bin/env bash\ntouch \"$2\"\n"
	if err := os.WriteFile(filepath.Join(scripts, "build-rootfs-from-oci.sh"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}

	var held bool
	err := withTemplateRootfs(context.Background(), scripts, "example/app:1", filepath.Join(dir, "nkpod"), func(template string) error {
		lock := templateLock(template)
		if lock.TryLock() {
			lock.Unlock()
			return nil
		}
		held = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !held {
		t.Fatal("template lock must be held while the template is being cloned")
	}
	if !templateLock(templateRootfsPath("example/app:1")).TryLock() {
		t.Fatal("template lock must be released after use")
	}
	templateLock(templateRootfsPath("example/app:1")).Unlock()
}

func TestEnforceTemplateCacheBudget_SkipsTemplateInUse(t *testing.T) {
	dir := t.TempDir()
	old := dataDir
	dataDir = dir
	t.Cleanup(func() { dataDir = old })

	t.Setenv("NAOKI_ROOTFS_TEMPLATE_MAX_COUNT", "1")
	t.Setenv("NAOKI_ROOTFS_TEMPLATE_MAX_BYTES", "100000000000")

	td := templatesDir()
	if err := os.MkdirAll(td, 0o755); err != nil {
		t.Fatal(err)
	}
	busy := filepath.Join(td, "busy.ext4")
	keep := filepath.Join(td, "keep.ext4")
	for _, p := range []string{busy, keep} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.Chtimes(busy, time.Now().Add(-time.Hour), time.Now().Add(-time.Hour))

	lock := templateLock(busy)
	lock.Lock()
	err := enforceTemplateCacheBudget(keep)
	lock.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(busy); err != nil {
		t.Fatalf("template in use must not be evicted: %v", err)
	}
}

func TestUnmountWithRetry(t *testing.T) {
	oldCmd, oldBackoff := umountCmd, umountBackoff
	t.Cleanup(func() { umountCmd, umountBackoff = oldCmd, oldBackoff })
	umountBackoff = 0

	busy := errors.New("exit status 32")
	t.Run("busy then free", func(t *testing.T) {
		calls := 0
		umountCmd = func(string) ([]byte, error) {
			calls++
			if calls < 3 {
				return []byte("target is busy"), busy
			}
			return nil, nil
		}
		if err := unmountWithRetry("/mnt/x"); err != nil {
			t.Fatal(err)
		}
		if calls != 3 {
			t.Fatalf("calls = %d, want 3", calls)
		}
	})
	t.Run("stays busy", func(t *testing.T) {
		calls := 0
		umountCmd = func(string) ([]byte, error) {
			calls++
			return []byte("target is busy"), busy
		}
		if err := unmountWithRetry("/mnt/x"); !errors.Is(err, busy) {
			t.Fatalf("err = %v, want the umount error", err)
		}
		if calls != umountAttempts {
			t.Fatalf("calls = %d, want %d", calls, umountAttempts)
		}
	})
}

// Clones share a template; only builders and eviction need it exclusively.
func TestTemplateLockSharesClonesAndExcludesWriters(t *testing.T) {
	lock := templateLock(filepath.Join(t.TempDir(), "shared.ext4"))
	for clone := range 2 {
		if !lock.TryRLock() {
			t.Fatalf("clone %d could not share the template", clone)
		}
	}
	if lock.TryLock() {
		t.Fatal("a writer acquired a template that clones were reading")
	}
	lock.RUnlock()
	lock.RUnlock()
	if !lock.TryLock() {
		t.Fatal("writer blocked after clones finished")
	}
	lock.Unlock()
}
