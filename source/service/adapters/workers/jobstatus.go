package workers

import (
	"fmt"
	"strings"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
)

// FromExecutionAttempt maps a completed execution attempt onto a job
// log-level status using the strict rules from the P1 plan:
//
//   - SUCCEEDED  ⇔ Attempt.Status==Succeeded AND StoppedReason==Done
//     AND (any outcome has diff/PR OR ticket is INVESTIGATION)
//   - UNWORKABLE ⇔ agent gave up, OR publish returned a provider error
//   - FAILED     ⇔ everything else (apply err, non-provider publish err,
//     wrong attempt status, empty-diff on IMPLEMENTATION ticket)
func FromExecutionAttempt(
	att ticketexecution.Attempt,
	outcomes []ticketexecution.WorkspaceOutcome,
	purpose ticket.Purpose,
	finalMessage string,
	applyErr, pubErr error,
) (job.LogStatus, string) {
	if applyErr != nil {
		return job.LogStatusFailed, fmt.Sprintf("apply: %v", applyErr)
	}

	// Agent gave up or hit a human-wait stop reason — external / non-controllable; do not auto-retry.
	if att.Status == ticketexecution.StatusGaveUp ||
		att.StoppedReason == ticketexecution.StoppedReasonGaveUp ||
		att.StoppedReason == ticketexecution.StoppedReasonNeedsClarification ||
		att.StoppedReason == ticketexecution.StoppedReasonBlockedExternal ||
		att.StoppedReason == ticketexecution.StoppedReasonCriticalProblem {
		note := fmt.Sprintf("agent gave up: %s", att.StoppedReason)
		if pubErr != nil {
			note += fmt.Sprintf("; publish: %v", pubErr)
		}
		return job.LogStatusUnworkable, note
	}

	if pubErr != nil {
		if output.IsProviderError(pubErr) {
			return job.LogStatusUnworkable, fmt.Sprintf("publish: provider: %v", pubErr)
		}
		return job.LogStatusFailed, fmt.Sprintf("publish: %v", pubErr)
	}

	if att.Status != ticketexecution.StatusSucceeded ||
		att.StoppedReason != ticketexecution.StoppedReasonDone {
		return job.LogStatusFailed, executionFailedNote(att, finalMessage)
	}

	// Succeeded+Done: require an artifact unless this is an investigation.
	hasArtifact := false
	for _, o := range outcomes {
		if o.Diff != "" || o.PRNumber != nil {
			hasArtifact = true
			break
		}
	}
	if !hasArtifact && purpose != ticket.PurposeInvestigation {
		return job.LogStatusFailed, "succeeded but produced no artifact"
	}

	return job.LogStatusSucceeded, ""
}

// executionFailedNote surfaces the process step's FinalMessage (setup
// stderr, gate notes, etc.) in the job log — not just stop reason + status.
func executionFailedNote(att ticketexecution.Attempt, finalMessage string) string {
	reason := string(att.StoppedReason)
	if att.StoppedReason == "" {
		reason = string(att.Status)
	}
	if detail := strings.TrimSpace(finalMessage); detail != "" {
		return truncateJobNote(fmt.Sprintf("%s: %s", reason, detail))
	}
	return fmt.Sprintf("attempt %s: %s", reason, att.Status)
}

const maxJobNoteLen = 2000

func truncateJobNote(s string) string {
	if len(s) <= maxJobNoteLen {
		return s
	}
	return s[:maxJobNoteLen] + "…"
}

// FromEvaluationErrors maps evaluation apply/publish errors onto a job
// log-level status. The evaluation process step does not produce a
// per-ticket attempt status; a Go-error-free process run is a success.
func FromEvaluationErrors(applyErr, pubErr error) (job.LogStatus, string) {
	if applyErr != nil {
		return job.LogStatusFailed, fmt.Sprintf("apply: %v", applyErr)
	}
	if pubErr != nil {
		if output.IsProviderError(pubErr) {
			return job.LogStatusUnworkable, fmt.Sprintf("publish: provider: %v", pubErr)
		}
		return job.LogStatusFailed, fmt.Sprintf("publish: %v", pubErr)
	}
	return job.LogStatusSucceeded, ""
}
