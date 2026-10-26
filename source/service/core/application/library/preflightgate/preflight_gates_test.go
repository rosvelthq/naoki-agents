package preflightgate

import (
	"testing"

	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/domain/ticketexecution"
)

func TestMissingRepoImage(t *testing.T) {
	if MissingRepoImage(nil, "acme/r") == nil {
		t.Fatal("expected gate")
	}
	build := &repoimagebuild.Build{Status: repoimagebuild.StatusSucceeded, Digest: "sha256:x"}
	if MissingRepoImage(build, "acme/r") != nil {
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

func TestSetupFailed(t *testing.T) {
	g := SetupFailed("acme/r", "parse naokifile", errTest{})
	if g.Reason != ticketexecution.StoppedReasonSetupFailed {
		t.Fatalf("reason %s", g.Reason)
	}
}

type errTest struct{}

func (errTest) Error() string { return "boom" }
