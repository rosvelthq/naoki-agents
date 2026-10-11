package library

import (
	"context"
	"strings"
	"testing"

	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/ports/output"
)

// recordingEnv answers every command successfully and remembers what ran.
type recordingEnv struct {
	commands [][]string
	tempDir  string
}

func (e *recordingEnv) Name() string                     { return "test" }
func (e *recordingEnv) Config() output.EnvironmentConfig { return output.EnvironmentConfig{} }
func (e *recordingEnv) Status() output.EnvironmentStatus { return output.EnvironmentActive }
func (e *recordingEnv) Disconnect() error                { return nil }

func (e *recordingEnv) Exec(_ context.Context, command []string, _ string) (output.ExecResult, error) {
	e.commands = append(e.commands, command)
	if len(command) == 3 && command[0] == "/bin/sh" && strings.Contains(command[2], "mktemp") {
		return output.ExecResult{Stdout: e.tempDir + "\n"}, nil
	}
	return output.ExecResult{}, nil
}

// The promote environment boots the repository's own image with an ephemeral
// volume at /workspace, and an anonymous Docker volume inherits whatever the
// image has there. Cloning into it fails with "destination path already exists
// and is not an empty directory" for every repository that builds into
// /workspace, so the checkout must go somewhere provably empty.
func TestScratchDir_cloneTargetIsNotTheWorkspaceMount(t *testing.T) {
	env := &recordingEnv{tempDir: "/tmp/tmp.AbCdEf"}

	dir, err := scratchDir(context.Background(), env)
	if err != nil {
		t.Fatalf("scratchDir: %v", err)
	}
	if dir != "/tmp/tmp.AbCdEf" {
		t.Fatalf("got checkout dir %q, want the mktemp output", dir)
	}
	if dir == agentlooptools.WorkspacePath {
		t.Fatal("checkout dir must not be the workspace mount")
	}
}

func TestScratchDir_rejectsEmptyPath(t *testing.T) {
	env := &recordingEnv{tempDir: "   "}
	if _, err := scratchDir(context.Background(), env); err == nil {
		t.Fatal("expected an error when mktemp reports no path")
	}
}

func TestScratchDir_reportsNonZeroExit(t *testing.T) {
	env := &failingEnv{}
	if _, err := scratchDir(context.Background(), env); err == nil {
		t.Fatal("expected an error when mktemp exits non-zero")
	}
}

type failingEnv struct{ recordingEnv }

func (e *failingEnv) Exec(context.Context, []string, string) (output.ExecResult, error) {
	return output.ExecResult{ExitCode: 127, Stderr: "mktemp: not found"}, nil
}
