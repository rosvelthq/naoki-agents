package shell

import (
	"os/exec"
	"time"

	"codara/core/domain"
)

func backgroundExec(p map[string]interface{}) domain.ToolResult {
	command := domain.PStr(p, "command")
	if command == "" {
		return domain.Fail("background_exec", "empty command")
	}
	workingDir := domain.PStr(p, "working_dir")

	cmd := exec.Command("bash", "-c", command)
	if workingDir != "" {
		cmd.Dir = workingDir
	}

	buf := newCappedBuffer(maxBackgroundOutputBytes)
	cmd.Stdout = buf
	cmd.Stderr = buf

	if err := cmd.Start(); err != nil {
		return domain.Fail("background_exec", "start: %v", err)
	}
	pid := cmd.Process.Pid

	bp := &bgProc{
		cmd:       cmd,
		output:    buf,
		startedAt: time.Now(),
	}

	go func() {
		_ = cmd.Wait()
		bp.mu.Lock()
		bp.done = true
		if cmd.ProcessState != nil {
			bp.exitCode = cmd.ProcessState.ExitCode()
		}
		bp.mu.Unlock()
	}()

	backgroundProcsMu.Lock()
	backgroundProcs[pid] = bp
	backgroundProcsMu.Unlock()

	return domain.Ok("background_exec", "started pid=%d — use read_output to check progress, kill_process to stop", pid)
}
