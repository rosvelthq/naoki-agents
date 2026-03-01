package shell

import (
	"codara/core/lib/params"
	"codara/core/lib/tools"
)

func killProcess(p map[string]interface{}) tools.Result {
	pid := params.PInt(p, "pid", 0)
	backgroundProcsMu.Lock()
	bp, exists := backgroundProcs[pid]
	backgroundProcsMu.Unlock()
	if !exists {
		return tools.Fail("kill_process", "no tracked process with pid=%d", pid)
	}
	bp.mu.Lock()
	alreadyDone := bp.done
	bp.mu.Unlock()
	if alreadyDone {
		return tools.Ok("kill_process", "process %d already exited", pid)
	}
	if err := bp.cmd.Process.Kill(); err != nil {
		return tools.Fail("kill_process", "kill pid=%d: %v", pid, err)
	}
	return tools.Ok("kill_process", "killed pid=%d", pid)
}
