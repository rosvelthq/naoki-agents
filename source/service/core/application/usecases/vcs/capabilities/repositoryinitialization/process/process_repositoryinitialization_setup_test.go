package process

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

type stageCall struct {
	stage  vcs.LinkSetupStage
	err    string
	linkID string
}

type trackSetups struct {
	output.VCSLinkSetupRepository
	calls []stageCall
}

func (s *trackSetups) Advance(_ context.Context, _ string, stage vcs.LinkSetupStage, errText, linkID string) error {
	s.calls = append(s.calls, stageCall{stage, errText, linkID})
	return nil
}

type trackBroadcast struct{ kinds []string }

func (b *trackBroadcast) Publish(_ context.Context, envs ...interfaces.BroadcastEnvelope) error {
	for _, e := range envs {
		b.kinds = append(b.kinds, e.Kind())
	}
	return nil
}

func newTracker() (*setupTracker, *trackSetups, *trackBroadcast) {
	s, b := &trackSetups{}, &trackBroadcast{}
	u := (&UseCase{}).WithSetups(s, b)
	return u.trackSetup("prj-1", "setup-1"), s, b
}

func TestSetupTracker_SuccessLinksWithTheNewLink(t *testing.T) {
	tr, s, b := newTracker()
	tr.advance(context.Background(), vcs.LinkSetupPreparing, "")
	tr.linkID = "link-1"
	tr.finish(context.Background(), Response{Status: job.LogStatusSucceeded}, nil)

	if len(s.calls) != 2 || s.calls[1] != (stageCall{vcs.LinkSetupLinked, "", "link-1"}) {
		t.Fatalf("calls = %+v", s.calls)
	}
	if len(b.kinds) != 2 {
		t.Fatalf("broadcasts = %v, want one per stage", b.kinds)
	}
}

func TestSetupTracker_HandledFailureKeepsTheNote(t *testing.T) {
	tr, s, _ := newTracker()
	tr.finish(context.Background(), Response{Status: job.LogStatusFailed, Note: "repository name already exists under this account"}, nil)

	if s.calls[0] != (stageCall{vcs.LinkSetupFailed, "repository name already exists under this account", ""}) {
		t.Fatalf("calls = %+v", s.calls)
	}
}

func TestSetupTracker_CrashIsAFailure(t *testing.T) {
	tr, s, _ := newTracker()
	tr.finish(context.Background(), Response{}, errors.New("build image: registry unreachable"))

	if s.calls[0].stage != vcs.LinkSetupFailed || s.calls[0].err != "build image: registry unreachable" {
		t.Fatalf("calls = %+v", s.calls)
	}
}

func TestSetupTracker_LegacyPayloadReportsNothing(t *testing.T) {
	s := &trackSetups{}
	tr := (&UseCase{}).WithSetups(s, nil).trackSetup("prj-1", "")
	tr.advance(context.Background(), vcs.LinkSetupPreparing, "")
	tr.finish(context.Background(), Response{Status: job.LogStatusSucceeded}, nil)

	if len(s.calls) != 0 {
		t.Fatalf("calls = %+v, want none without a setup id", s.calls)
	}
}
