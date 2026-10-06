package environments

import (
	"context"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/application/unit"
)

func TestSupervisorInstallCommand_usesDistinctHeredocDelimiter(t *testing.T) {
	cmd := SupervisorInstallCommand("#!/bin/sh\necho run\nEOF")
	if !strings.Contains(cmd, "<<'NAOKI_SUPERVISOR'") {
		t.Fatal("expected NAOKI_SUPERVISOR heredoc delimiter")
	}
	if strings.Contains(cmd, "<<'EOF'") {
		t.Fatal("should not use EOF delimiter")
	}
}

func TestRunSupervisorScript_startsRunInNewSession(t *testing.T) {
	script := RunSupervisorScript(nil)
	if !strings.Contains(script, "setsid /bin/sh /tmp/naoki-run.sh") {
		t.Fatal("expected setsid when starting RUN so Exec teardown does not SIGHUP it")
	}
}

type readinessExecutor struct {
	state  string
	status string
	ports  string
	log    string
}

func (e *readinessExecutor) Exec(_ context.Context, argv []string, _ string) (unit.Result, error) {
	script := argv[len(argv)-1]
	switch {
	case strings.Contains(script, "probe_port=$(printf"):
		return unit.Result{Stdout: e.state + "\n"}, nil
	case strings.Contains(script, "wildcard_ports="):
		return unit.Result{Stdout: e.ports + "\n"}, nil
	case strings.Contains(script, "/tmp/naoki-run.status"):
		return unit.Result{Stdout: e.status + "\n"}, nil
	case strings.Contains(script, "line_count=0"):
		return unit.Result{Stdout: e.log}, nil
	default:
		return unit.Result{}, nil
	}
}

func TestWaitEnvironmentReadyWildcard(t *testing.T) {
	err := WaitEnvironmentReady(context.Background(), &readinessExecutor{state: "wildcard"}, 3000, "/", time.Second)
	if err != nil {
		t.Fatal(err)
	}
}

func TestWaitEnvironmentReadyCrashed(t *testing.T) {
	err := WaitEnvironmentReady(context.Background(), &readinessExecutor{
		state: "none", status: "crashed", log: "missing module\n",
	}, 3000, "/", time.Second)
	if err == nil || !strings.Contains(err.Error(), "the app (RUN) exited before listening on port 3000") || !strings.Contains(err.Error(), "missing module") {
		t.Fatalf("err=%v", err)
	}
}

func TestWaitEnvironmentReadyLoopback(t *testing.T) {
	oldGrace := readinessLoopbackGrace
	readinessLoopbackGrace = 0
	t.Cleanup(func() { readinessLoopbackGrace = oldGrace })
	err := WaitEnvironmentReady(context.Background(), &readinessExecutor{
		state: "loopback", status: "running", log: "ready locally\n",
	}, 4173, "/", time.Second)
	if err == nil || !strings.Contains(err.Error(), "127.0.0.1:4173 only") || !strings.Contains(err.Error(), "ready locally") {
		t.Fatalf("err=%v", err)
	}
}

func TestWaitEnvironmentReadyTimeoutReportsWrongPort(t *testing.T) {
	err := WaitEnvironmentReady(context.Background(), &readinessExecutor{
		state: "none", status: "running", ports: "8080(wildcard)", log: "server started\n",
	}, 3000, "/", 0)
	if err == nil || !strings.Contains(err.Error(), "nothing listened on port 3000 after 0s") ||
		!strings.Contains(err.Error(), "8080(wildcard)") || !strings.Contains(err.Error(), "server started") {
		t.Fatalf("err=%v", err)
	}
}
