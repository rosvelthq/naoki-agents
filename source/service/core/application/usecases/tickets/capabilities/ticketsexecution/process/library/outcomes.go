package library

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/application/library/preflightgate"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/ticketexecution"
)

// GateFailedAttempt builds a terminal Failed attempt for a preflight gate.
func GateFailedAttempt(jobID, ticketID string, gate *preflightgate.Failure) ticketexecution.Attempt {
	startedAt := time.Now()
	completedAt := startedAt
	return ticketexecution.Attempt{
		ID:            NewAttemptID(),
		TicketID:      ticketID,
		JobID:         jobID,
		Status:        ticketexecution.StatusFailed,
		StartedAt:     startedAt,
		StoppedReason: gate.Reason,
		CompletedAt:   &completedAt,
	}
}

// MarkAttemptFailed sets terminal Failed fields on an in-flight attempt.
func MarkAttemptFailed(att ticketexecution.Attempt, reason ticketexecution.StoppedReason, _ string) ticketexecution.Attempt {
	completedAt := time.Now()
	att.Status = ticketexecution.StatusFailed
	att.StoppedReason = reason
	att.CompletedAt = &completedAt
	return att
}

func OutcomesAtBase(attemptID string, sessions []*Session, branchName string) []ticketexecution.WorkspaceOutcome {
	out := make([]ticketexecution.WorkspaceOutcome, 0, len(sessions))
	for _, s := range sessions {
		out = append(out, ticketexecution.WorkspaceOutcome{
			AttemptID:    attemptID,
			RepositoryID: s.Env.Repo.ID,
			BranchName:   branchName,
			BaseSHA:      s.BaseSHA,
			HeadSHA:      s.BaseSHA,
		})
	}
	return out
}

// WorkspaceCatalog builds prompt catalog entries from bootstrapped sessions.
// Name is the tool `workspace` argument: prefer the live environment key
// (endpoint container / service name), fall back to repo ShortName.
func WorkspaceCatalog(sessions []*Session) []WorkspaceCatalogEntry {
	catalog := make([]WorkspaceCatalogEntry, 0, len(sessions))
	for _, s := range sessions {
		name := strings.TrimSpace(s.Env.ShortName)
		if s.Pod != nil {
			if live := strings.TrimSpace(s.Face); live != "" {
				name = live
			}
		}
		catalog = append(catalog, WorkspaceCatalogEntry{
			Name:          name,
			FullName:      s.Env.Repo.FullName,
			DefaultBranch: s.Env.Branch,
			Workflows:     workflowNames(s.Env.Naoki),
		})
	}
	return catalog
}

func AppendNote(msg, note string) string {
	if strings.TrimSpace(msg) == "" {
		return note
	}
	return msg + "\n\n" + note
}

func workflowNames(nf naokifile.Naokifile) []string {
	names := make([]string, 0, len(nf.Workflows.Scripts))
	for name := range nf.Workflows.Scripts {
		names = append(names, name)
	}
	return names
}

// NewAttemptID returns a random attempt identifier.
func NewAttemptID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("att-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}
