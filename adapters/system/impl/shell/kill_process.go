package shell

import "codara/core/domain"

func killProcess(p map[string]interface{}) domain.ToolResult {
	pid := domain.PInt(p, "pid", 0)
	backgroundProcsMu.Lock()
	bp, exists := backgroundProcs[pid]
	backgroundProcsMu.Unlock()
	if !exists {
		return domain.Fail("kill_process", "no tracked process with pid=%d", pid)
	}
	bp.mu.Lock()
	alreadyDone := bp.done
	bp.mu.Unlock()
	if alreadyDone {
		return domain.Ok("kill_process", "process %d already exited", pid)
	}
	if err := bp.cmd.Process.Kill(); err != nil {
		return domain.Fail("kill_process", "kill pid=%d: %v", pid, err)
	}
	return domain.Ok("kill_process", "killed pid=%d", pid)
}
