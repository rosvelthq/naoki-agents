package environments

import (
	"strings"
	"testing"
)

// RUN runs in its own session; stopping only its sh wrapper left the dev server on the
// port, so a restart whose new RUN crashed still passed readiness.
func TestRunSupervisorScript_StopsRunsWholeProcessGroup(t *testing.T) {
	script := RunSupervisorScript(nil)
	if !strings.Contains(script, `kill -TERM -"$pid"`) || !strings.Contains(script, `kill -KILL -"$pid"`) {
		t.Fatalf("supervisor does not signal RUN's process group:\n%s", script)
	}
}
