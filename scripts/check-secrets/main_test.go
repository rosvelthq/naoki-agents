package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCheckTrackedDotEnv(t *testing.T) {
	err := checkTrackedDotEnv([]string{"a/.env", "x/.env.example"})
	if err == nil {
		t.Fatal("want error for tracked .env")
	}
	if err := checkTrackedDotEnv([]string{"x/.env.example"}); err != nil {
		t.Fatal(err)
	}
}

func TestRunChecks_cleanRepo(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init")
	runGit(t, dir, "config", "user.email", "t@example.com")
	runGit(t, dir, "config", "user.name", "t")

	readme := filepath.Join(dir, "README")
	if err := os.WriteFile(readme, []byte("ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "README")
	runGit(t, dir, "commit", "-m", "init")

	if err := RunChecks(dir); err != nil {
		t.Fatal(err)
	}
}

func TestRunChecks_rejectsDotEnv(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init")
	runGit(t, dir, "config", "user.email", "t@example.com")
	runGit(t, dir, "config", "user.name", "t")

	envPath := filepath.Join(dir, ".env")
	if err := os.WriteFile(envPath, []byte("x=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", ".env")
	runGit(t, dir, "commit", "-m", "bad")

	if err := RunChecks(dir); err == nil {
		t.Fatal("want error for tracked .env")
	}
}

func TestRunChecks_rejectsPEMInGoFile(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init")
	runGit(t, dir, "config", "user.email", "t@example.com")
	runGit(t, dir, "config", "user.name", "t")

	g := filepath.Join(dir, "x.go")
	pemLine := "-----BEGIN FAKE " +
		"PRIVATE KEY-----\n"
	if err := os.WriteFile(g, []byte("const x = `"+pemLine+"`\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "x.go")
	runGit(t, dir, "commit", "-m", "bad")

	if err := RunChecks(dir); err == nil {
		t.Fatal("want error for PEM armor in tracked file")
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}
