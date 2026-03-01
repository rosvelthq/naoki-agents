package shell

import (
	"strings"
	"testing"
	"time"
)

func TestBackgroundExec_ReadOutput_KillProcess(t *testing.T) {
	res := backgroundExec(map[string]interface{}{
		"command": "echo started; sleep 10",
	})
	if !res.Success {
		t.Fatalf("background_exec failed: %s", res.Output)
	}
	pid := extractPid(res.Output)
	if pid <= 0 {
		t.Fatalf("could not parse pid from %q", res.Output)
	}

	time.Sleep(50 * time.Millisecond)
	res2 := readOutput(map[string]interface{}{"pid": float64(pid)})
	if !res2.Success {
		t.Fatalf("read_output failed: %s", res2.Output)
	}
	if !strings.Contains(res2.Output, "started") {
		t.Errorf("expected 'started' in output: %q", res2.Output)
	}

	res3 := killProcess(map[string]interface{}{"pid": float64(pid)})
	if !res3.Success {
		t.Fatalf("kill_process failed: %s", res3.Output)
	}
}

func TestReadOutput_UnknownPid(t *testing.T) {
	res := readOutput(map[string]interface{}{"pid": 999999})
	if res.Success {
		t.Fatal("expected failure for unknown pid")
	}
}

func TestKillProcess_UnknownPid(t *testing.T) {
	res := killProcess(map[string]interface{}{"pid": 999999})
	if res.Success {
		t.Fatal("expected failure for unknown pid")
	}
}
