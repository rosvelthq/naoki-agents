package library

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/library/gitpersist"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
)

// PublishRoute is VCS routing for one captured workspace (maps to process.WorkspacePublishRoute).
type PublishRoute struct {
	RepositoryID   string
	RepoKey        string
	BaseBranch     string
	InstallationID string
}

// SessionCapture is the per-repo capture result before apply/publish.
type SessionCapture struct {
	Outcome           ticketexecution.WorkspaceOutcome
	Route             PublishRoute
	FinalMessage      string
	TryPush           bool
	UncommittedSample string // set when persist left a dirty tree (for caller logging)
	PushErr           error  // set when git persist/push failed after a successful attempt
}

// CaptureSession diffs the workspace and force-persists successful execution work.
// Investigation / non-success attempts skip persist.
func CaptureSession(
	ctx context.Context,
	purpose ticket.Purpose,
	att ticketexecution.Attempt,
	s *Session,
	msg string,
) SessionCapture {
	diff, headSHA := CaptureDiff(ctx, s.Environment, s.BaseSHA)
	wo := ticketexecution.WorkspaceOutcome{
		AttemptID:    att.ID,
		RepositoryID: s.Env.Repo.ID,
		BranchName:   s.BranchName,
		BaseSHA:      s.BaseSHA,
		HeadSHA:      headSHA,
		Diff:         diff,
	}
	if wo.HeadSHA == "" {
		wo.HeadSHA = s.BaseSHA
	}

	out := SessionCapture{
		Outcome: wo,
		Route: PublishRoute{
			RepositoryID:   s.Env.Repo.ID,
			RepoKey:        s.Env.Owner + "/" + s.Env.Name,
			BaseBranch:     s.Env.Branch,
			InstallationID: s.Env.InstallationRID,
		},
		FinalMessage: msg,
	}

	if att.Status != ticketexecution.StatusSucceeded || purpose == ticket.PurposeInvestigation {
		return out
	}

	// Ephemeral env: never leave dirty/unpushed work behind. Force push so a
	// non-fast-forward reject cannot strand the only copy of the work.
	pres, perr := gitpersist.Persist(ctx, s.Environment, gitpersist.Options{
		Message: "chore: persist execution workspace before capture",
		Force:   true,
	})
	if perr != nil {
		out.PushErr = perr
		if dirty, sample := WorkspaceDirtySample(ctx, s.Environment); dirty {
			out.UncommittedSample = sample
		}
		out.FinalMessage = AppendNote(out.FinalMessage, fmt.Sprintf(
			"persist failed for %s: %v", s.Env.ShortName, perr,
		))
		out.Outcome.HeadSHA = out.Outcome.BaseSHA
		return out
	}

	if pres.Branch != "" {
		out.Outcome.BranchName = pres.Branch
	}
	diff, headSHA = CaptureDiff(ctx, s.Environment, s.BaseSHA)
	out.Outcome.Diff = diff
	if headSHA != "" {
		out.Outcome.HeadSHA = headSHA
	} else if pres.HeadSHA != "" {
		out.Outcome.HeadSHA = pres.HeadSHA
	}
	if pres.Committed || pres.Pushed {
		out.TryPush = true
	}
	return out
}
