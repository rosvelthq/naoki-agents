package shell

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// setupBareRemote creates a bare repo with one initial commit on `main` that
// the Workspace can clone from. Returns the remote path.
func setupBareRemote(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	seed := filepath.Join(base, "seed")
	bare := filepath.Join(base, "remote.git")

	run := func(dir string, name string, args ...string) {
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=seed", "GIT_AUTHOR_EMAIL=seed@example.com",
			"GIT_COMMITTER_NAME=seed", "GIT_COMMITTER_EMAIL=seed@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s %v: %v — %s", name, args, err, out)
		}
	}

	if err := os.MkdirAll(seed, 0o755); err != nil {
		t.Fatal(err)
	}
	run(seed, "git", "init", "-b", "main")
	if err := os.WriteFile(filepath.Join(seed, "README.md"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(seed, "git", "add", ".")
	run(seed, "git", "commit", "-m", "seed")
	run(base, "git", "clone", "--bare", seed, bare)
	return bare
}

func TestWorkspace_CloneCommitPushBotIdentity(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	ctx := context.Background()
	remote := setupBareRemote(t)
	dest := filepath.Join(t.TempDir(), "checkout")

	w := New()
	if err := w.Clone(ctx, remote, "main", dest); err != nil {
		t.Fatalf("Clone: %v", err)
	}
	if err := w.Checkout(ctx, dest, "feature/x"); err != nil {
		t.Fatalf("Checkout: %v", err)
	}

	// Clean tree → HasChanges false, Commit not expected yet.
	if changed, err := w.HasChanges(ctx, dest); err != nil || changed {
		t.Fatalf("HasChanges clean: %v, %v", changed, err)
	}

	// Mutate → HasChanges true.
	if err := os.WriteFile(filepath.Join(dest, "NEW.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := w.StageAll(ctx, dest); err != nil {
		t.Fatalf("StageAll: %v", err)
	}
	if changed, err := w.HasChanges(ctx, dest); err != nil || !changed {
		t.Fatalf("HasChanges dirty: %v, %v", changed, err)
	}

	sha, err := w.Commit(ctx, dest, "add new")
	if err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if len(sha) < 7 {
		t.Fatalf("unexpected sha %q", sha)
	}

	// Author + committer should both be the bot identity.
	out, err := exec.Command("git", "-C", dest, "log", "-1", "--format=%an|%ae|%cn|%ce").Output()
	if err != nil {
		t.Fatalf("git log: %v", err)
	}
	got := strings.TrimSpace(string(out))
	want := botName + "|" + botEmail + "|" + botName + "|" + botEmail
	if got != want {
		t.Errorf("identity = %q, want %q", got, want)
	}

	// Push back to the bare remote and confirm the ref lands.
	if err := w.Push(ctx, dest, "feature/x"); err != nil {
		t.Fatalf("Push: %v", err)
	}
	refs, err := exec.Command("git", "-C", remote, "show-ref", "refs/heads/feature/x").Output()
	if err != nil || !strings.Contains(string(refs), "refs/heads/feature/x") {
		t.Fatalf("push did not land: %v / %q", err, refs)
	}
}

func TestWorkspace_SetRemoteURL(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	ctx := context.Background()
	remote := setupBareRemote(t)
	dest := filepath.Join(t.TempDir(), "checkout")

	w := New()
	if err := w.Clone(ctx, remote, "main", dest); err != nil {
		t.Fatalf("Clone: %v", err)
	}
	newURL := "https://x-access-token:fresh@example.invalid/foo/bar.git"
	if err := w.SetRemoteURL(ctx, dest, newURL); err != nil {
		t.Fatalf("SetRemoteURL: %v", err)
	}
	out, err := exec.Command("git", "-C", dest, "remote", "get-url", "origin").Output()
	if err != nil {
		t.Fatalf("remote get-url: %v", err)
	}
	if got := strings.TrimSpace(string(out)); got != newURL {
		t.Errorf("remote url = %q, want %q", got, newURL)
	}
}

func TestWorkspace_ErrorRedactsToken(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	ctx := context.Background()
	w := New()
	// Clone from a bogus URL that contains a fake token. Git will embed the
	// URL in its error output — we want to confirm redactToken scrubs it.
	err := w.Clone(ctx, "https://x-access-token:ghs_SECRET@127.0.0.1:1/nope.git", "main", filepath.Join(t.TempDir(), "x"))
	if err == nil {
		t.Fatal("expected clone to fail")
	}
	// Either git redacts the token itself (newer versions strip user info
	// from error messages) or redactToken catches it — in both cases the raw
	// token must not appear in the wrapped error.
	if strings.Contains(err.Error(), "ghs_SECRET") {
		t.Errorf("error leaked token: %v", err)
	}
}
