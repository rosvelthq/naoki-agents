package library

import (
	"testing"

	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/domain/ticketexecution"
)

func TestGateMissingRepoImage(t *testing.T) {
	if GateMissingRepoImage(nil, "acme/r") == nil {
		t.Fatal("expected gate")
	}
	build := &repoimagebuild.Build{
		Status:      repoimagebuild.StatusSucceeded,
		Digest:      "sha256:x",
		SmokeStatus: repoimagebuild.SmokeStatusPassed,
	}
	if GateMissingRepoImage(build, "acme/r") != nil {
		t.Fatal("unexpected gate")
	}
	build.SmokeStatus = repoimagebuild.SmokeStatusFailed
	if GateMissingRepoImage(build, "acme/r") == nil {
		t.Fatal("expected gate for failed smoke")
	}
	build.SmokeStatus = ""
	if GateMissingRepoImage(build, "acme/r") == nil {
		t.Fatal("expected gate for empty smoke")
	}
	build.SmokeStatus = repoimagebuild.SmokeStatusSkipped
	build.SmokeSkipReason = repoimagebuild.SkipReasonNoWorkflowScripts
	if GateMissingRepoImage(build, "acme/r") != nil {
		t.Fatal("unexpected gate for skipped-no-scripts")
	}
	build.SmokeSkipReason = repoimagebuild.SkipReasonAwaitingConfiguration
	if GateMissingRepoImage(build, "acme/r") == nil {
		t.Fatal("expected gate for awaiting_configuration skip")
	}
}

func TestLinkDefaultBranch(t *testing.T) {
	if LinkDefaultBranch("") != "main" {
		t.Fatal("default branch")
	}
	if LinkDefaultBranch("dev") != "dev" {
		t.Fatal("explicit branch")
	}
}

func TestGateSetupFailed(t *testing.T) {
	g := GateSetupFailed("acme/r", "parse naokifile", errTest{})
	if g.Reason != ticketexecution.StoppedReasonSetupFailed {
		t.Fatalf("reason %s", g.Reason)
	}
}

type errTest struct{}

func (errTest) Error() string { return "boom" }
