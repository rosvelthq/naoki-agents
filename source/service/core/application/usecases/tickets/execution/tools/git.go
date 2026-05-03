package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/ports/output"
)

func init() {
	register("git_status", gitStatus)
	register("git_diff", gitDiff)
	register("git_commit", gitCommit)
}

// Bot identity baked into every commit the agent makes. Set via
// `-c user.*` rather than `git config` so concurrent workspaces in
// the same image cannot leak identity into each other.
const (
	commitAuthorName  = "naoki[bot]"
	commitAuthorEmail = "naoki-bot@example.com"
)

func gitStatus(ctx context.Context, rt output.ContainerRuntime, containerID string, _ json.RawMessage) (Result, error) {
	res, err := rt.Exec(ctx, containerID,
		[]string{"git", "-C", WorkspacePath, "status", "--porcelain"}, WorkspacePath)
	if err != nil {
		return Result{}, fmt.Errorf("git_status: %w", err)
	}
	if res.ExitCode != 0 {
		return feedback("git_status: exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return Result{Content: res.Stdout}, nil
}

type gitDiffArgs struct {
	Ref string `json:"ref"`
}

func gitDiff(ctx context.Context, rt output.ContainerRuntime, containerID string, raw json.RawMessage) (Result, error) {
	var a gitDiffArgs
	if err := decodeArgs(raw, &a); err != nil {
		return feedback("%v", err)
	}
	cmd := []string{"git", "-C", WorkspacePath, "diff"}
	if a.Ref != "" {
		cmd = append(cmd, a.Ref)
	}
	res, err := rt.Exec(ctx, containerID, cmd, WorkspacePath)
	if err != nil {
		return Result{}, fmt.Errorf("git_diff: %w", err)
	}
	if res.ExitCode != 0 {
		return feedback("git_diff: exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return Result{Content: res.Stdout}, nil
}

type gitCommitArgs struct {
	Message    string   `json:"message"`
	Paths      []string `json:"paths"`
	AllowEmpty bool     `json:"allow_empty"`
}

// gitCommit stages requested paths (or everything when paths is empty)
// and creates one commit under the bot identity. Pre-commit hooks are
// honoured: a hook rejection comes back as feedback so the agent can
// fix the offending content and retry. Returns the new HEAD SHA and the
// post-commit `git status --porcelain` so the agent sees what is still
// uncommitted.
func gitCommit(ctx context.Context, rt output.ContainerRuntime, containerID string, raw json.RawMessage) (Result, error) {
	var a gitCommitArgs
	if err := decodeArgs(raw, &a); err != nil {
		return feedback("%v", err)
	}
	if strings.TrimSpace(a.Message) == "" {
		return feedback("git_commit: message is required")
	}

	addCmd := []string{"git", "-C", WorkspacePath, "add"}
	if len(a.Paths) > 0 {
		addCmd = append(addCmd, "--")
		addCmd = append(addCmd, a.Paths...)
	} else {
		addCmd = append(addCmd, "-A")
	}
	addRes, err := rt.Exec(ctx, containerID, addCmd, WorkspacePath)
	if err != nil {
		return Result{}, fmt.Errorf("git_commit add: %w", err)
	}
	if addRes.ExitCode != 0 {
		return feedback("git_commit: git add exit %d: %s", addRes.ExitCode, strings.TrimSpace(addRes.Stderr))
	}

	commitCmd := []string{
		"git", "-C", WorkspacePath,
		"-c", "user.name=" + commitAuthorName,
		"-c", "user.email=" + commitAuthorEmail,
		"commit", "-m", a.Message,
	}
	if a.AllowEmpty {
		commitCmd = append(commitCmd, "--allow-empty")
	}
	commitRes, err := rt.Exec(ctx, containerID, commitCmd, WorkspacePath)
	if err != nil {
		return Result{}, fmt.Errorf("git_commit: %w", err)
	}
	if commitRes.ExitCode != 0 {
		return feedback("git_commit: exit %d\nstdout:\n%s\nstderr:\n%s",
			commitRes.ExitCode,
			strings.TrimSpace(commitRes.Stdout),
			strings.TrimSpace(commitRes.Stderr))
	}

	headRes, err := rt.Exec(ctx, containerID,
		[]string{"git", "-C", WorkspacePath, "rev-parse", "HEAD"}, WorkspacePath)
	if err != nil {
		return Result{}, fmt.Errorf("git_commit rev-parse: %w", err)
	}
	statusRes, err := rt.Exec(ctx, containerID,
		[]string{"git", "-C", WorkspacePath, "status", "--porcelain"}, WorkspacePath)
	if err != nil {
		return Result{}, fmt.Errorf("git_commit status: %w", err)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "committed %s\n", strings.TrimSpace(headRes.Stdout))
	if remaining := strings.TrimSpace(statusRes.Stdout); remaining != "" {
		b.WriteString("uncommitted changes remain:\n")
		b.WriteString(remaining)
		b.WriteString("\n")
	} else {
		b.WriteString("working tree clean\n")
	}
	return Result{Content: b.String()}, nil
}
