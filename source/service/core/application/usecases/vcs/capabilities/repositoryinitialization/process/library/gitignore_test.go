package library

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"naokiagents/service/core/ports/output"
)

// shellEnv runs the command on the test host. The guard this file writes is a
// shell expression, so asserting on the string would only restate it; running
// it is what shows a scaffold's own .gitignore survives.
type shellEnv struct{ err error }

func (e *shellEnv) Name() string                     { return "test" }
func (e *shellEnv) Config() output.EnvironmentConfig { return output.EnvironmentConfig{} }
func (e *shellEnv) Status() output.EnvironmentStatus { return output.EnvironmentActive }
func (e *shellEnv) Disconnect() error                { return nil }

func (e *shellEnv) Exec(ctx context.Context, command []string, workdir string) (output.ExecResult, error) {
	if e.err != nil {
		return output.ExecResult{}, e.err
	}
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Dir = workdir
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	code := 0
	if err := cmd.Run(); err != nil {
		// A non-zero exit is a result here, like the real adapter; anything
		// else is the test host failing.
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			return output.ExecResult{}, err
		}
		code = exitErr.ExitCode()
	}
	return output.ExecResult{ExitCode: code, Stdout: stdout.String(), Stderr: stderr.String()}, nil
}

func TestEnsureGitignore_WritesTheFallbackWhenTheScaffoldShippedNone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	res, err := EnsureGitignore(context.Background(), &shellEnv{}, dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.ExitCode != 0 {
		t.Fatalf("exit %d: %s", res.ExitCode, res.Stderr)
	}

	got, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		t.Fatalf("no .gitignore written: %v", err)
	}
	if string(got) != DefaultGitignore {
		t.Errorf("content = %q", got)
	}
	// The one line the incident was about.
	if !strings.Contains(string(got), "node_modules/") {
		t.Errorf("fallback does not ignore node_modules: %q", got)
	}
}

func TestEnsureGitignore_LeavesTheScaffoldsOwnAlone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	const own = "# from create-next-app\n.next/\n"
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(own), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := EnsureGitignore(context.Background(), &shellEnv{}, dir); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != own {
		t.Errorf("overwrote the template's own .gitignore: %q", got)
	}
}
