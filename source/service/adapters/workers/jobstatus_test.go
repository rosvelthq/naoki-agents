package workers_test

import (
	"errors"
	"strings"
	"testing"

	"naokiagents/service/adapters/workers"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
)

func TestFromExecutionAttempt(t *testing.T) {
	succeeded := ticketexecution.Attempt{
		Status:        ticketexecution.StatusSucceeded,
		StoppedReason: ticketexecution.StoppedReasonDone,
	}
	succeededOutcomes := []ticketexecution.WorkspaceOutcome{
		{Diff: "--- a\n+++ b\n"},
	}
	succeededNoDiff := ticketexecution.Attempt{
		Status:        ticketexecution.StatusSucceeded,
		StoppedReason: ticketexecution.StoppedReasonDone,
	}
	gaveUp := ticketexecution.Attempt{
		Status:        ticketexecution.StatusGaveUp,
		StoppedReason: ticketexecution.StoppedReasonGaveUp,
	}
	failed := ticketexecution.Attempt{
		Status:        ticketexecution.StatusFailed,
		StoppedReason: ticketexecution.StoppedReasonBudgetTokens,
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
			name:       "happy path implementation with diff",
			att:        succeeded,
			outcomes:   succeededOutcomes,
			purpose:    ticket.PurposeImplementation,
			wantStatus: job.LogStatusSucceeded,
		},
		{
			name:       "happy path investigation no diff",
			att:        succeededNoDiff,
			purpose:    ticket.PurposeInvestigation,
			wantStatus: job.LogStatusSucceeded,
		},
		{
			name:        "empty diff implementation → FAILED",
			att:         succeededNoDiff,
			purpose:     ticket.PurposeImplementation,
			wantStatus:  job.LogStatusFailed,
			wantNoteKey: "no artifact",
		},
		{
			name:        "apply error → FAILED",
			att:         succeeded,
			outcomes:    succeededOutcomes,
			purpose:     ticket.PurposeImplementation,
			applyErr:    bareErr,
			wantStatus:  job.LogStatusFailed,
			wantNoteKey: "apply:",
		},
		{
			name:        "provider publish error → UNWORKABLE",
			att:         succeeded,
			outcomes:    succeededOutcomes,
			purpose:     ticket.PurposeImplementation,
			pubErr:      provErr,
			wantStatus:  job.LogStatusUnworkable,
			wantNoteKey: "provider",
		},
		{
			name:        "bare publish error → FAILED",
			att:         succeeded,
			outcomes:    succeededOutcomes,
			purpose:     ticket.PurposeImplementation,
			pubErr:      bareErr,
			wantStatus:  job.LogStatusFailed,
			wantNoteKey: "publish:",
		},
		{
			name:        "gave_up → UNWORKABLE",
			att:         gaveUp,
			purpose:     ticket.PurposeImplementation,
			wantStatus:  job.LogStatusUnworkable,
			wantNoteKey: "gave up",
		},
		{
			name:        "failed attempt → FAILED",
			att:         failed,
			purpose:     ticket.PurposeImplementation,
			wantStatus:  job.LogStatusFailed,
			wantNoteKey: "attempt",
		},
		{
			name:         "setup failed includes final message",
			att:          ticketexecution.Attempt{Status: ticketexecution.StatusFailed, StoppedReason: ticketexecution.StoppedReasonSetupFailed},
			purpose:      ticket.PurposeImplementation,
			finalMessage: "acme/app: setup exit 1: npm ERR!",
			wantStatus:   job.LogStatusFailed,
			wantNoteKey:  "SETUP_FAILED: acme/app: setup exit 1: npm ERR!",
		},
		{
			name:        "apply error takes precedence over gave-up status",
			att:         gaveUp,
			purpose:     ticket.PurposeImplementation,
			applyErr:    bareErr,
			wantStatus:  job.LogStatusFailed,
			wantNoteKey: "apply:",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			status, note := workers.FromExecutionAttempt(tc.att, tc.outcomes, tc.purpose, tc.finalMessage, tc.applyErr, tc.pubErr)
			if status != tc.wantStatus {
				t.Errorf("status = %q, want %q (note: %q)", status, tc.wantStatus, note)
			}
			if tc.wantNoteKey != "" && !strings.Contains(note, tc.wantNoteKey) {
				t.Errorf("note = %q, want it to contain %q", note, tc.wantNoteKey)
			}
		})
	}
}

func TestFromEvaluationErrors(t *testing.T) {
	provErr := &output.ProviderError{Err: errors.New("tracker 503")}
	bareErr := errors.New("db error")

	tests := []struct {
		name        string
		applyErr    error
		pubErr      error
		wantStatus  job.LogStatus
		wantNoteKey string
	}{
		{name: "all ok → SUCCEEDED", wantStatus: job.LogStatusSucceeded},
		{
			name:        "apply error → FAILED",
			applyErr:    bareErr,
			wantStatus:  job.LogStatusFailed,
			wantNoteKey: "apply:",
		},
		{
			name:        "provider publish error → UNWORKABLE",
			pubErr:      provErr,
			wantStatus:  job.LogStatusUnworkable,
			wantNoteKey: "provider",
		},
		{
			name:        "bare publish error → FAILED",
			pubErr:      bareErr,
			wantStatus:  job.LogStatusFailed,
			wantNoteKey: "publish:",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			status, note := workers.FromEvaluationErrors(tc.applyErr, tc.pubErr)
			if status != tc.wantStatus {
				t.Errorf("status = %q, want %q (note: %q)", status, tc.wantStatus, note)
			}
			if tc.wantNoteKey != "" && !strings.Contains(note, tc.wantNoteKey) {
				t.Errorf("note = %q, want it to contain %q", note, tc.wantNoteKey)
			}
		})
	}
}
