package library

import (
	"context"
	"fmt"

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
	Outcome             ticketexecution.WorkspaceOutcome
	Route               PublishRoute
	FinalMessage        string
	TryPush             bool
	UncommittedSample   string // set when agent finished with dirty tree (for caller logging)
	PushErr             error  // set when git push failed after a successful attempt
}

// CaptureSession diffs the workspace, applies investigation warnings, and optionally pushes.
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

	if dirty, sample := WorkspaceDirtySample(ctx, s.Environment); dirty {
		out.UncommittedSample = sample
		warning := fmt.Sprintf("WARNING [%s]: agent called done with uncommitted changes; these will not ship.\n%s",
			s.Env.ShortName, sample)
		out.FinalMessage = AppendNote(msg, warning)
	}

	if !wo.HasDelta() {
		return out
	}

	out.TryPush = true
	if perr := PushBranch(ctx, s.Environment, s.BranchName); perr != nil {
		out.PushErr = perr
		note := fmt.Sprintf("push failed for %s: %v", s.Env.ShortName, perr)
		out.FinalMessage = AppendNote(out.FinalMessage, note)
		out.Outcome.HeadSHA = out.Outcome.BaseSHA
	}
	return out
}
