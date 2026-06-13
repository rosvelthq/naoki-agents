// Package joboutcome maps a completed execution attempt onto orc_job_logs status.
package joboutcome

import (
	"fmt"
	"strings"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
)

// FromAttempt maps process/apply/publish results onto a job log status.
func FromAttempt(
	att ticketexecution.Attempt,
	outcomes []ticketexecution.WorkspaceOutcome,
	purpose ticket.Purpose,
	finalMessage string,
	applyErr, pubErr error,
) (job.LogStatus, string) {
	if applyErr != nil {
		return job.LogStatusFailed, fmt.Sprintf("apply: %v", applyErr)
	}

	if att.StoppedReason == ticketexecution.StoppedReasonBlockedDependency {
		note := strings.TrimSpace(finalMessage)
		if note == "" {
			note = "dependency blocked"
		}
		return job.LogStatusUnworkable, truncateNote(note)
	}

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
		return job.LogStatusFailed, failedNote(att, finalMessage)
	}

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

func failedNote(att ticketexecution.Attempt, finalMessage string) string {
	reason := string(att.StoppedReason)
	if att.StoppedReason == "" {
		reason = string(att.Status)
	}
	if detail := strings.TrimSpace(finalMessage); detail != "" {
		return truncateNote(fmt.Sprintf("%s: %s", reason, detail))
	}
	return fmt.Sprintf("attempt %s: %s", reason, att.Status)
}

const maxNoteLen = 2000

func truncateNote(s string) string {
	if len(s) <= maxNoteLen {
		return s
	}
	return s[:maxNoteLen] + "…"
}
