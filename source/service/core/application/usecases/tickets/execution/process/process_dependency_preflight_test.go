package process

import (
	"context"
	"testing"

	"naokiagents/service/core/application/services/dependencyanalyzer"
	proclib "naokiagents/service/core/application/usecases/tickets/execution/process/library"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
)

type mockDependencyAnalyzer struct {
	prefBlocker *dependencyanalyzer.DetectedBlocker
	prefErr     error
}

func (m mockDependencyAnalyzer) AnalyzeDependencies(context.Context, string) (dependencyanalyzer.AnalyzeResult, error) {
	return dependencyanalyzer.AnalyzeResult{}, nil
}
func (m mockDependencyAnalyzer) ApplyBlocker(context.Context, string, string, dependencyanalyzer.DetectedBlocker) error {
	return nil
}
func (m mockDependencyAnalyzer) ApplySuggestions(context.Context, string, string, string, []dependencyanalyzer.DetectedBlocker) error {
	return nil
}
func (m mockDependencyAnalyzer) BeforeMoveToInProgress(context.Context, string, string) error { return nil }
func (m mockDependencyAnalyzer) PreflightCheck(_ context.Context, _, _, _ string) (*dependencyanalyzer.DetectedBlocker, error) {
	return m.prefBlocker, m.prefErr
}
func (m mockDependencyAnalyzer) PostPublishCheck(context.Context, string, string, string, []string) (*dependencyanalyzer.DetectedBlocker, error) {
	return nil, nil
}

func TestCheckDependencyPreflight_ReturnsGateWhenBlocked(t *testing.T) {
	u := &UseCase{deps: mockDependencyAnalyzer{prefBlocker: &dependencyanalyzer.DetectedBlocker{
		BlockerTicketID: "peer-1",
		Reason:          "file overlap 40%",
		Confidence:      0.8,
	}}}
	gate := u.checkDependencyPreflight(context.Background(), "job-1", "org-1", "t-1")
	if gate == nil {
		t.Fatal("expected gate")
	}
	if gate.Reason != ticketexecution.StoppedReasonBlockedDependency {
		t.Fatalf("reason = %q, want blocked_dependency", gate.Reason)
	}
	if gate.Note == "" {
		t.Fatal("expected note")
	}
}

func TestCheckDependencyPreflight_NilWhenClear(t *testing.T) {
	u := &UseCase{deps: mockDependencyAnalyzer{}}
	if gate := u.checkDependencyPreflight(context.Background(), "", "org-1", "t-1"); gate != nil {
		t.Fatalf("gate = %+v, want nil", gate)
	}
}

func TestCheckDependencyPreflight_NilWhenDepsUnset(t *testing.T) {
	u := &UseCase{}
	if gate := u.checkDependencyPreflight(context.Background(), "", "org-1", "t-1"); gate != nil {
		t.Fatalf("gate = %+v, want nil", gate)
	}
}

func TestGateResponse_BlockedDependencyAttempt(t *testing.T) {
	u := &UseCase{}
	gate := proclib.GateBlockedDependency("peer-1", "overlap")
	resp := u.gateResponse(Command{JobID: "job-1", TicketID: "t-1"}, &proclib.Resolved{
		Ticket: &ticket.Ticket{ID: "t-1"},
	}, gate)
	if resp.Attempt.StoppedReason != ticketexecution.StoppedReasonBlockedDependency {
		t.Fatalf("stopped reason = %q", resp.Attempt.StoppedReason)
	}
	if resp.Attempt.Status != ticketexecution.StatusFailed {
		t.Fatalf("status = %q, want FAILED", resp.Attempt.Status)
	}
}
