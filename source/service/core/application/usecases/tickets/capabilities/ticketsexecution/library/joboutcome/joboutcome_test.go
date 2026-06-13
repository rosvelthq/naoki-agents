package joboutcome_test

import (
	"errors"
	"strings"
	"testing"

	"naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/library/joboutcome"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
)

func TestFromAttempt(t *testing.T) {
	succeeded := ticketexecution.Attempt{
		Status:        ticketexecution.StatusSucceeded,
		StoppedReason: ticketexecution.StoppedReasonDone,
	}
	succeededOutcomes := []ticketexecution.WorkspaceOutcome{{Diff: "--- a\n+++ b\n"}}
	succeededNoDiff := ticketexecution.Attempt{
		Status:        ticketexecution.StatusSucceeded,
		StoppedReason: ticketexecution.StoppedReasonDone,
	}
	provErr := &output.ProviderError{Err: errors.New("github 502")}
	bareErr := errors.New("db timeout")

	tests := []struct {
		name         string
		att          ticketexecution.Attempt
		outcomes     []ticketexecution.WorkspaceOutcome
		purpose      ticket.Purpose
		finalMessage string
		applyErr     error
		pubErr       error
		wantStatus   job.LogStatus
		wantNoteKey  string
	}{
		{
			name: "happy path implementation with diff", att: succeeded,
			outcomes: succeededOutcomes, purpose: ticket.PurposeImplementation,
			wantStatus: job.LogStatusSucceeded,
		},
		{
			name: "happy path investigation no diff", att: succeededNoDiff,
			purpose: ticket.PurposeInvestigation, wantStatus: job.LogStatusSucceeded,
		},
		{
			name: "empty diff implementation → FAILED", att: succeededNoDiff,
			purpose: ticket.PurposeImplementation, wantStatus: job.LogStatusFailed, wantNoteKey: "no artifact",
		},
		{
			name: "apply error → FAILED", att: succeeded, outcomes: succeededOutcomes,
			purpose: ticket.PurposeImplementation, applyErr: bareErr,
			wantStatus: job.LogStatusFailed, wantNoteKey: "apply:",
		},
		{
			name: "provider publish error → UNWORKABLE", att: succeeded, outcomes: succeededOutcomes,
			purpose: ticket.PurposeImplementation, pubErr: provErr,
			wantStatus: job.LogStatusUnworkable, wantNoteKey: "provider",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			status, note := joboutcome.FromAttempt(tc.att, tc.outcomes, tc.purpose, tc.finalMessage, tc.applyErr, tc.pubErr)
			if status != tc.wantStatus {
				t.Errorf("status = %q, want %q (note: %q)", status, tc.wantStatus, note)
			}
			if tc.wantNoteKey != "" && !strings.Contains(note, tc.wantNoteKey) {
				t.Errorf("note = %q, want it to contain %q", note, tc.wantNoteKey)
			}
		})
	}
}

func TestFromAttempt_GaveUp(t *testing.T) {
	gaveUp := ticketexecution.Attempt{Status: ticketexecution.StatusGaveUp, StoppedReason: ticketexecution.StoppedReasonGaveUp}
	status, note := joboutcome.FromAttempt(gaveUp, nil, ticket.PurposeImplementation, "", nil, nil)
	if status != job.LogStatusUnworkable || !strings.Contains(note, "gave up") {
		t.Fatalf("status=%q note=%q", status, note)
	}
}

func TestFromAttempt_BlockedDependency_Unworkable(t *testing.T) {
	const gateNote = "blocked by ticket peer-1: overlap"
	att := ticketexecution.Attempt{
		Status:        ticketexecution.StatusFailed,
		StoppedReason: ticketexecution.StoppedReasonBlockedDependency,
	}
	status, note := joboutcome.FromAttempt(att, nil, ticket.PurposeImplementation, gateNote, nil, nil)
	if status != job.LogStatusUnworkable {
		t.Fatalf("status = %q, want UNWORKABLE", status)
	}
	if !strings.Contains(note, gateNote) {
		t.Fatalf("note = %q, want gate message", note)
	}
	if strings.Contains(note, "gave up") {
		t.Fatalf("note = %q, must not say agent gave up", note)
	}
}
