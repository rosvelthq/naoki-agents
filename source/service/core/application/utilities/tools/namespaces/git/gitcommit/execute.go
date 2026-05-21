package gitcommit

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/utilities/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

const (
	authorName  = "naoki[bot]"
	authorEmail = "naoki-bot@example.com"
)

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteWorkspace(ctx, t.host, Name, call, Run)
}

func Run(ctx context.Context, rt output.ContainerRuntime, containerID string, raw json.RawMessage) (core.Result, error) {
	var a struct {
		Message    string   `json:"message"`
		Paths      []string `json:"paths"`
		AllowEmpty bool     `json:"allow_empty"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	if strings.TrimSpace(a.Message) == "" {
		return core.Feedback("%s: message is required", Name)
	}

	addCmd := []string{"git", "-C", core.WorkspacePath, "add"}
	if len(a.Paths) > 0 {
		addCmd = append(addCmd, "--")
		addCmd = append(addCmd, a.Paths...)
	} else {
		addCmd = append(addCmd, "-A")
	}
	addRes, err := rt.Exec(ctx, containerID, addCmd, core.WorkspacePath)
	if err != nil {
		return core.Result{}, fmt.Errorf("%s add: %w", Name, err)
	}
	if addRes.ExitCode != 0 {
		return core.Feedback("%s: git add exit %d: %s", Name, addRes.ExitCode, strings.TrimSpace(addRes.Stderr))
	}

	commitCmd := []string{
		"git", "-C", core.WorkspacePath,
		"-c", "user.name=" + authorName,
		"-c", "user.email=" + authorEmail,
		"commit", "-m", a.Message,
	}
	if a.AllowEmpty {
		commitCmd = append(commitCmd, "--allow-empty")
	}
	commitRes, err := rt.Exec(ctx, containerID, commitCmd, core.WorkspacePath)
	if err != nil {
		return core.Result{}, fmt.Errorf("%s: %w", Name, err)
	}
	if commitRes.ExitCode != 0 {
		return core.Feedback("%s: exit %d\nstdout:\n%s\nstderr:\n%s",
			Name,
			commitRes.ExitCode,
			strings.TrimSpace(commitRes.Stdout),
			strings.TrimSpace(commitRes.Stderr))
	}

	headRes, err := rt.Exec(ctx, containerID,
		[]string{"git", "-C", core.WorkspacePath, "rev-parse", "HEAD"}, core.WorkspacePath)
	if err != nil {
		return core.Result{}, fmt.Errorf("%s rev-parse: %w", Name, err)
	}
	statusRes, err := rt.Exec(ctx, containerID,
		[]string{"git", "-C", core.WorkspacePath, "status", "--porcelain"}, core.WorkspacePath)
	if err != nil {
		return core.Result{}, fmt.Errorf("%s status: %w", Name, err)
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
	return core.Result{Content: b.String()}, nil
}
