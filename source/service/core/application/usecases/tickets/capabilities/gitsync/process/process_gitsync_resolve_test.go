package process_test

import (
	"testing"

	"naokiagents/service/core/application/library/gitensure"
)

func TestPhaseC_EscalateBeforeAgent(t *testing.T) {
	t.Parallel()
	paths := []string{"package.json", "yarn.lock"}
	bad := gitensure.EscalatePaths(paths)
	if len(bad) != 1 || bad[0] != "yarn.lock" {
		t.Fatalf("escalate = %v", bad)
	}
}

func TestPhaseC_PackageJSONEligible(t *testing.T) {
	t.Parallel()
	if gitensure.ShouldEscalate("package.json") {
		t.Fatal("package.json must be agent-resolvable")
	}
}
