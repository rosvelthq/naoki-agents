package naokifileevaluation

import (
	"context"
	"encoding/json"
	"testing"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

type statusSpy struct {
	calls []statusCall
}

type statusCall struct {
	repoID        string
	status        naokifile.WorkspaceStatus
	lastError     string
	markEvaluated bool
}

func (s *statusSpy) GetByRepoID(context.Context, string) (output.VirtualNaokifile, error) {
	panic("unused")
}
func (s *statusSpy) Upsert(context.Context, string, []byte) (output.VirtualNaokifile, error) {
	panic("unused")
}
func (s *statusSpy) EnsureUnconfigured(context.Context, string) error { return nil }
func (s *statusSpy) SetWorkspaceStatus(_ context.Context, repoID string, status naokifile.WorkspaceStatus, lastError string, markEvaluated bool) error {
	s.calls = append(s.calls, statusCall{repoID: repoID, status: status, lastError: lastError, markEvaluated: markEvaluated})
	return nil
}
func (s *statusSpy) GetWorkspace(context.Context, string) (output.NaokifileWorkspace, error) {
	panic("unused")
}
func (s *statusSpy) ListWorkspacesByRepoIDs(context.Context, []string) (map[string]output.NaokifileWorkspace, error) {
	panic("unused")
}
func (s *statusSpy) MarkSuperseded(context.Context, string) error { return nil }
func (s *statusSpy) Delete(context.Context, string) error         { return nil }

func TestReleaseInterrupted_ignoresOtherKinds(t *testing.T) {
	spy := &statusSpy{}
	payload, _ := json.Marshal(map[string]string{"repository_id": "repo-1"})
	ReleaseInterrupted(context.Background(), spy, nil, nil, job.Job{
		Kind:    job.KindExecution,
		Payload: payload,
	}, "ignored")
	if len(spy.calls) != 0 {
		t.Fatalf("expected no status updates, got %d", len(spy.calls))
	}
}

func TestReleaseInterrupted_resetsWhenRetriesRemain(t *testing.T) {
	spy := &statusSpy{}
	payload, _ := json.Marshal(map[string]string{"repository_id": "repo-1"})
	ReleaseInterrupted(context.Background(), spy, nil, nil, job.Job{
		Kind:        job.KindNaokifileEvaluation,
		Payload:     payload,
		Attempt:     1,
		MaxAttempts: 3,
	}, "stale reclaim")
	if len(spy.calls) != 1 {
		t.Fatalf("expected 1 status update, got %d", len(spy.calls))
	}
	got := spy.calls[0]
	if got.repoID != "repo-1" || got.status != naokifile.WorkspaceStatusUnconfigured || got.lastError != "" {
		t.Fatalf("unexpected status call: %+v", got)
	}
}

func TestReleaseInterrupted_marksFailedWhenRetriesExhausted(t *testing.T) {
	spy := &statusSpy{}
	payload, _ := json.Marshal(map[string]string{"repository_id": "repo-1"})
	ReleaseInterrupted(context.Background(), spy, nil, nil, job.Job{
		Kind:        job.KindNaokifileEvaluation,
		Payload:     payload,
		Attempt:     3,
		MaxAttempts: 3,
	}, "worker panic: boom")
	if len(spy.calls) != 1 {
		t.Fatalf("expected 1 status update, got %d", len(spy.calls))
	}
	got := spy.calls[0]
	if got.status != naokifile.WorkspaceStatusFailed || got.lastError != "worker panic: boom" {
		t.Fatalf("unexpected status call: %+v", got)
	}
}

func TestInterruptedWorkspaceStatus(t *testing.T) {
	status, msg := interruptedWorkspaceStatus(job.Job{Attempt: 1, MaxAttempts: 3}, "retry me")
	if status != naokifile.WorkspaceStatusUnconfigured || msg != "" {
		t.Fatalf("got (%s, %q), want UNCONFIGURED with empty error", status, msg)
	}
	status, msg = interruptedWorkspaceStatus(job.Job{Attempt: 3, MaxAttempts: 3}, "")
	if status != naokifile.WorkspaceStatusFailed || msg != "job interrupted" {
		t.Fatalf("got (%s, %q), want FAILED with default error", status, msg)
	}
}
