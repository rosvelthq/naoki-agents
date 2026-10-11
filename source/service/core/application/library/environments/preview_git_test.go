package environments

import (
	"context"
	"strings"
	"testing"

	"naokiagents/service/core/ports/output"
)

type captureEnv struct {
	command []string
	workdir string
	result  output.ExecResult
}

func (e *captureEnv) Name() string                     { return "capture" }
func (e *captureEnv) Config() output.EnvironmentConfig { return output.EnvironmentConfig{} }
func (e *captureEnv) Status() output.EnvironmentStatus { return output.EnvironmentActive }
func (e *captureEnv) Disconnect() error                { return nil }
func (e *captureEnv) Exec(_ context.Context, command []string, workdir string) (output.ExecResult, error) {
	e.command = command
	e.workdir = workdir
	return e.result, nil
}

func TestIgnorePreviewManagedEdits_MarksEveryPreviewFile(t *testing.T) {
	env := &captureEnv{}
	if err := IgnorePreviewManagedEdits(context.Background(), env, "/workspace"); err != nil {
		t.Fatalf("IgnorePreviewManagedEdits: %v", err)
	}
	if env.workdir != "/workspace" {
		t.Fatalf("workdir = %q, want /workspace", env.workdir)
	}
	if len(env.command) < 3 || env.command[0] != "/bin/sh" {
		t.Fatalf("unexpected command %v", env.command)
	}
	script := env.command[2]
	if !strings.Contains(script, "update-index --skip-worktree") {
		t.Fatalf("script does not use skip-worktree: %q", script)
	}
	// Only Next.js repos: the guard must be present so a non-Next package.json is
	// never silenced.
	if !strings.Contains(script, "p.dependencies&&p.dependencies.next") {
		t.Fatalf("script is missing the Next.js guard: %q", script)
	}
	// Every file the preview boot touches must be covered, or the one it misses
	// leaks into the agent's commit.
	for _, f := range []string{"next.config.ts", "next.config.js", "next.config.mjs", "package.json", "tsconfig.json"} {
		if !strings.Contains(script, f) {
			t.Fatalf("script does not cover %q: %q", f, script)
		}
	}
}

func TestIgnorePreviewManagedEdits_NoWorkingDirIsNoop(t *testing.T) {
	env := &captureEnv{}
	if err := IgnorePreviewManagedEdits(context.Background(), env, "  "); err != nil {
		t.Fatalf("IgnorePreviewManagedEdits: %v", err)
	}
	if env.command != nil {
		t.Fatalf("expected no exec for empty working dir, got %v", env.command)
	}
}

func TestIgnorePreviewManagedEdits_PropagatesNonZeroExit(t *testing.T) {
	env := &captureEnv{result: output.ExecResult{ExitCode: 2, Stderr: "boom"}}
	if err := IgnorePreviewManagedEdits(context.Background(), env, "/workspace"); err == nil {
		t.Fatalf("expected error on non-zero exit")
	}
}
