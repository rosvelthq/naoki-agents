package phases

import (
	"context"
	"strings"
	"testing"

	"naokiagents/service/core/application/unit"
)

// recordingPod answers every command with exit 0 and keeps what it was asked to run.
type recordingPod struct{ commands []string }

func (p *recordingPod) Exec(_ context.Context, argv []string, _ string) (unit.Result, error) {
	p.commands = append(p.commands, strings.Join(argv, " "))
	return unit.Result{ExitCode: 0}, nil
}

// The supervisor stops RUN with `pkill -f '/tmp/naoki-run.sh'`. A restart command whose
// own command line holds that path is killed by the restart it asked for (exit -1).
func TestRestartSupervisor_CommandDoesNotMatchTheSupervisorKillPattern(t *testing.T) {
	pod := &recordingPod{}
	if err := RestartSupervisor(context.Background(), Booted{Key: "web", Pod: pod, WorkingDir: "/workspace"}, nil); err != nil {
		t.Fatalf("RestartSupervisor: %v", err)
	}
	if len(pod.commands) != 2 {
		t.Fatalf("commands = %d, want the liveness check and the restart", len(pod.commands))
	}
	if restart := pod.commands[1]; strings.Contains(restart, "/tmp/naoki-run.sh") {
		t.Fatalf("restart command holds the pkill pattern:\n%s", restart)
	}
}
