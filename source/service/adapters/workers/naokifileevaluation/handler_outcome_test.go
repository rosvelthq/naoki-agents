package naokifileevaluation

import (
	"context"
	"testing"

	naokifileeval "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/evaluation"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/naokifile"
)

// cancelAwareSpy fails like a database call does when its context is gone.
type cancelAwareSpy struct{ statusSpy }

func (s *cancelAwareSpy) SetWorkspaceStatus(ctx context.Context, repoID string, status naokifile.WorkspaceStatus, lastError string, markEvaluated bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.statusSpy.SetWorkspaceStatus(ctx, repoID, status, lastError, markEvaluated)
}

// A cancelled evaluation still records how it ended: the workspace used to
// stay EVALUATING forever because the status write shared the dead context.
func TestRecordOutcomeSurvivesACancelledJob(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	spy := &cancelAwareSpy{}
	h := &Handler{naokifiles: spy}

	h.recordOutcome(ctx, "repo-1", "job-1", naokifileeval.Response{Status: job.LogStatusFailed, Note: "agent stopped (CANCELLED)"}, nil)

	if len(spy.calls) != 1 || spy.calls[0].status != naokifile.WorkspaceStatusFailed || spy.calls[0].lastError != "agent stopped (CANCELLED)" {
		t.Fatalf("calls = %+v, want one FAILED with the note", spy.calls)
	}
}

func TestReleaseInterruptedSurvivesACancelledJob(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	spy := &cancelAwareSpy{}
	ReleaseInterrupted(ctx, spy, nil, nil, job.Job{Kind: job.KindNaokifileEvaluation, Payload: []byte(`{"repository_id":"repo-1"}`), Attempt: 2, MaxAttempts: 3}, "worker panic")
	if len(spy.calls) != 1 || spy.calls[0].status != naokifile.WorkspaceStatusFailed {
		t.Fatalf("calls = %+v, want one FAILED", spy.calls)
	}
}
