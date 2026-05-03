package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"naokiagents/service/core/ports/output"
)

func init() {
	register("run", runShell)
}

type runArgs struct {
	Command        string `json:"command"`
	TimeoutSeconds int    `json:"timeout_seconds"`
}

const (
	runDefaultTimeoutSeconds = 60
	runMaxTimeoutSeconds     = 300
)

func runShell(ctx context.Context, rt output.ContainerRuntime, containerID string, raw json.RawMessage) (Result, error) {
	var a runArgs
	if err := decodeArgs(raw, &a); err != nil {
		return feedback("%v", err)
	}
	if strings.TrimSpace(a.Command) == "" {
		return feedback("run: empty command")
	}
	timeout := a.TimeoutSeconds
	if timeout <= 0 {
		timeout = runDefaultTimeoutSeconds
	}
	if timeout > runMaxTimeoutSeconds {
		timeout = runMaxTimeoutSeconds
	}
	// Exec inside the container under sh -c so the model can pipe /
	// chain commands. The host never sees the string — argv goes to
	// the runtime's exec, which passes it to the container. The
	// timeout is enforced inside the container by `timeout`.
	cmd := []string{"timeout", "--signal=KILL", strconv.Itoa(timeout), "sh", "-c", a.Command}
	res, err := rt.Exec(ctx, containerID, cmd, WorkspacePath)
	if err != nil {
		return Result{}, fmt.Errorf("run: %w", err)
	}
	out, _ := json.Marshal(struct {
		Exit   int    `json:"exit"`
		Stdout string `json:"stdout"`
		Stderr string `json:"stderr"`
	}{Exit: res.ExitCode, Stdout: res.Stdout, Stderr: res.Stderr})
	return Result{Content: string(out)}, nil
}
