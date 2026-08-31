package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEnforceTemplateCacheBudget_LRUAndCount(t *testing.T) {
	dir := t.TempDir()
	old := dataDir
	dataDir = dir
	t.Cleanup(func() { dataDir = old })

	t.Setenv("NAOKI_ROOTFS_TEMPLATE_MAX_COUNT", "2")
	t.Setenv("NAOKI_ROOTFS_TEMPLATE_MAX_BYTES", "100000000000") // huge

	td := templatesDir()
	if err := os.MkdirAll(td, 0o755); err != nil {
		t.Fatal(err)
	}

	a := filepath.Join(td, "img-a.ext4")
	b := filepath.Join(td, "img-b.ext4")
	c := filepath.Join(td, "img-c.ext4")
	for i, p := range []string{a, b, c} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		stamp := stringsTrimExt4(p) + ".stamp"
		if err := os.WriteFile(stamp, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		past := time.Now().Add(-time.Duration(3-i) * time.Hour)
		_ = os.Chtimes(p, past, past)
	}

	if err := enforceTemplateCacheBudget(c); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(a); !os.IsNotExist(err) {
		t.Fatalf("oldest a should be evicted, err=%v", err)
	}
	if _, err := os.Stat(b); err != nil {
		t.Fatalf("b should remain: %v", err)
	}
	if _, err := os.Stat(c); err != nil {
		t.Fatalf("keep c should remain: %v", err)
	}
	if _, err := os.Stat(stringsTrimExt4(a) + ".stamp"); !os.IsNotExist(err) {
		t.Fatal("stamp for a should be gone")
	}
}

func TestEnforceTemplateCacheBudget_Bytes(t *testing.T) {
	dir := t.TempDir()
	old := dataDir
	dataDir = dir
	t.Cleanup(func() { dataDir = old })

	t.Setenv("NAOKI_ROOTFS_TEMPLATE_MAX_COUNT", "100")
	t.Setenv("NAOKI_ROOTFS_TEMPLATE_MAX_BYTES", "9")

	td := templatesDir()
	if err := os.MkdirAll(td, 0o755); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(td, "keep.ext4")
	oldP := filepath.Join(td, "old.ext4")
	if err := os.WriteFile(keep, []byte("12345"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldP, []byte("12345"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(oldP, time.Now().Add(-time.Hour), time.Now().Add(-time.Hour))
	_ = os.Chtimes(keep, time.Now(), time.Now())

	if err := enforceTemplateCacheBudget(keep); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(oldP); !os.IsNotExist(err) {
		t.Fatal("old should be evicted by byte budget")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatal(err)
	}
}

func stringsTrimExt4(p string) string {
	return p[:len(p)-len(".ext4")]
}
