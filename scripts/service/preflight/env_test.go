package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRequireDotenvFile_missing(t *testing.T) {
	err := requireDotenvFile(filepath.Join(t.TempDir(), "missing.env"))
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "missing") {
		t.Fatalf("unexpected: %v", err)
	}
}

func TestValidateGithubPrivateKeyPath(t *testing.T) {
	dir := t.TempDir()
	pem := filepath.Join(dir, "key.pem")
	if err := os.WriteFile(pem, []byte("test pem placeholder\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := validateGithubPrivateKeyPath(pem, dir); err != nil {
		t.Fatalf("absolute: %v", err)
	}
	if err := validateGithubPrivateKeyPath("key.pem", dir); err != nil {
		t.Fatalf("relative: %v", err)
	}
	if err := validateGithubPrivateKeyPath("", dir); err == nil {
		t.Fatal("expected empty error")
	}
	if err := validateGithubPrivateKeyPath(filepath.Join(dir, "nope.pem"), dir); err == nil {
		t.Fatal("expected missing file error")
	}
}

func TestResolveKeyPath_tilde(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	got, err := resolveKeyPath("~/foo.pem", "/tmp")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, "foo.pem")
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestValidateMinimalBootEnv_ok(t *testing.T) {
	err := validateMinimalBootEnv(map[string]string{
		"INTERNAL__DATABASE_URLS__PRIMARY":     "postgresql://postgres:postgres@127.0.0.1:11022/postgres",
		"EXTERNALS__SUPABASE__URL":             "http://127.0.0.1:11021",
		"EXTERNALS__SUPABASE__PUBLISHABLE_KEY": "sb_publishable_test",
	})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
}

func TestValidateMinimalBootEnv_missingKey(t *testing.T) {
	err := validateMinimalBootEnv(map[string]string{
		"INTERNAL__DATABASE_URLS__PRIMARY": "postgresql://postgres:postgres@127.0.0.1:11022/postgres",
		"EXTERNALS__SUPABASE__URL":         "http://127.0.0.1:11021",
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "EXTERNALS__SUPABASE__PUBLISHABLE_KEY") {
		t.Fatalf("unexpected: %v", err)
	}
}
