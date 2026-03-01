package shell

import (
	"fmt"
	"time"

	"codara/core/lib/params"
	"codara/core/lib/tools"
)

func readOutput(p map[string]interface{}) tools.Result {
	pid := params.PInt(p, "pid", 0)
	backgroundProcsMu.RLock()
	bp, exists := backgroundProcs[pid]
	backgroundProcsMu.RUnlock()
	if !exists {
		return tools.Fail("read_output", "no tracked process with pid=%d", pid)
	}
	bp.mu.Lock()
	out := bp.output.String()
	done := bp.done
	code := bp.exitCode
	running := time.Since(bp.startedAt).Round(time.Millisecond)
	bp.mu.Unlock()

	header := fmt.Sprintf("pid: %d | running: %v | done: %v", pid, running, done)
	if done {
		header += fmt.Sprintf(" | exit_code: %d", code)
	}
	if out == "" {
		out = "(no output yet)"
	}
	return tools.Ok("read_output", "%s\n---\n%s", header, out)
}
