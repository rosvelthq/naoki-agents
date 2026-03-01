package shell

import (
	"os/exec"
	"strings"
	"time"

	"codara/core/lib/params"
	"codara/core/lib/tools"
)

func bash(p map[string]interface{}) tools.Result {
	command := params.PStr(p, "command")
	if command == "" {
		return tools.Fail("bash", "empty command")
	}
	workingDir := params.PStr(p, "working_dir")
	timeoutMs := params.PInt(p, "timeout_ms", defaultBashTimeoutMs)
	timeout := time.Duration(timeoutMs) * time.Millisecond

	cmd := exec.Command("bash", "-c", command)
	if workingDir != "" {
		cmd.Dir = workingDir
	}

	done := make(chan struct{})
	var out []byte
	var cmdErr error
	go func() {
		out, cmdErr = cmd.CombinedOutput()
		close(done)
	}()

	select {
	case <-done:
		text := strings.TrimSpace(string(out))
		if cmdErr != nil {
			return tools.Fail("bash", "exit error: %v\n%s", cmdErr, text)
		}
		return tools.Ok("bash", "%s", text)
	case <-time.After(timeout):
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		return tools.Fail("bash", "command timed out after %v — use background_exec for long-running processes", timeout)
	}
}
