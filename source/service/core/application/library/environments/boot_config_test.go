package environments

import (
	"strings"
	"testing"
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
