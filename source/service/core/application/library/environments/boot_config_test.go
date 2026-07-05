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
