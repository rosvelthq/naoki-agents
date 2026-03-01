package shell

import (
	"os/exec"
	"time"

	"codara/core/lib/params"
	"codara/core/lib/tools"
)

func backgroundExec(p map[string]interface{}) tools.Result {
	command := params.PStr(p, "command")
	if command == "" {
		return tools.Fail("background_exec", "empty command")
	}
	workingDir := params.PStr(p, "working_dir")

	cmd := exec.Command("bash", "-c", command)
	if workingDir != "" {
		cmd.Dir = workingDir
	}

	buf := newCappedBuffer(maxBackgroundOutputBytes)
	cmd.Stdout = buf
	cmd.Stderr = buf

	if err := cmd.Start(); err != nil {
		return tools.Fail("background_exec", "start: %v", err)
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

	return tools.Ok("background_exec", "started pid=%d — use read_output to check progress, kill_process to stop", pid)
}
