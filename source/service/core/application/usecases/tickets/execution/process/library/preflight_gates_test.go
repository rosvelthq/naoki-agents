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
	build := &repoimagebuild.Build{Status: repoimagebuild.StatusSucceeded, Digest: "sha256:x"}
	if GateMissingRepoImage(build, "acme/r") != nil {
		t.Fatal("unexpected gate")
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
