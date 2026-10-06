package run

import (
	"strings"
	"testing"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
)

func TestFailureNoteIncludesLastOutcomeSummary(t *testing.T) {
	last := "smoke: smoke failed in RUN: nothing listened on port 3000"
	got := failureNote(agentloopsvc.StopGaveUp, 3, 3, last)
	if !strings.Contains(got, "after 3 failed set_naokifile attempts") || !strings.Contains(got, "last failure: "+last) {
		t.Fatalf("failureNote=%q", got)
	}
}
