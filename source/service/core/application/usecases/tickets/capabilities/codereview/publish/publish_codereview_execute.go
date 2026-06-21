package publish

import (
	"context"
	"fmt"
	"strings"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	crsystemthread "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/library/systemthread"
	publib "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/publish/library"
	"naokiagents/service/core/domain/codereview"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/vcs"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	resp := Response{}

	if cmd.TicketID != "" {
		_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
			TicketIDs: []string{cmd.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindCodeReview),
			Action: broadcastutil.ActionPublishingResult,
		})
	}

	if cmd.TicketID != "" {
		if err := u.postSystemThread(ctx, cmd); err != nil {
			return resp, err
		}
	}

	if cmd.PRNumber > 0 && cmd.InstallationID != "" {
		mergeAttempted, mergeErr, err := u.postVCSReview(ctx, cmd)
		resp.MergeAttempted = mergeAttempted
		resp.MergeErr = mergeErr
		if err != nil {
			return resp, err
		}
	}

	return resp, nil
}

func (u *UseCase) postSystemThread(ctx context.Context, cmd Command) error {
	thread, err := crsystemthread.FindOrCreate(ctx, u.tickets, cmd.TicketID)
	if err != nil {
		return err
	}
	existing, _, err := u.tickets.ListMessages(ctx, thread.ID, 0, 200)
	if err != nil {
		return fmt.Errorf("list messages: %w", err)
	}
	for _, m := range existing {
		if publib.HasMarkerForJob(m.Message, cmd.JobID) {
			return nil
		}
	}
	body := publib.FormatTrackerComment(cmd.JobID, cmd.Verdict, cmd.Score, cmd.PRNumber, cmd.RepoKey, cmd.Review)
	msg := ticket.Message{
		ThreadID:  thread.ID,
		AccountID: nil,
		Author:    ticket.AuthorAgent,
		Message:   body,
	}
	if _, _, err := u.tickets.CreateMessage(ctx, msg); err != nil {
		return fmt.Errorf("create system message: %w", err)
	}
	return nil
}

func (u *UseCase) postVCSReview(ctx context.Context, cmd Command) (mergeAttempted bool, mergeErr error, err error) {
	owner, repoName, err := splitFullName(cmd.RepoKey)
	if err != nil {
		return false, nil, err
	}
	provider, err := u.vcs.ForInstallation(ctx, cmd.InstallationID)
	if err != nil {
		return false, nil, fmt.Errorf("resolve vcs provider: %w", err)
	}

	// Always COMMENT — the agent is the PR author and GitHub rejects
	// APPROVE/REQUEST_CHANGES from the same identity (422).
	if err := provider.CreateReview(ctx, owner, repoName, cmd.PRNumber, vcs.CreateReviewInput{
		State: vcs.ReviewStateCommented,
		Body:  publib.FormatReviewBody(cmd.Score, cmd.Verdict, cmd.Review, u.autoMerge),
	}); err != nil {
		return false, nil, fmt.Errorf("create review on %s#%d: %w", cmd.RepoKey, cmd.PRNumber, err)
	}

	if cmd.Verdict == codereview.VerdictApprove && u.autoMerge {
		mergeAttempted = true
		if err := provider.MergePR(ctx, owner, repoName, cmd.PRNumber, vcs.MergeMethodSquash); err != nil {
			mergeErr = fmt.Errorf("merge PR %s#%d: %w", cmd.RepoKey, cmd.PRNumber, err)
		}
	}
	return mergeAttempted, mergeErr, nil
}

func splitFullName(full string) (owner, name string, err error) {
	for i := 0; i < len(full); i++ {
		if full[i] == '/' {
			if i == 0 || i == len(full)-1 {
				return "", "", fmt.Errorf("invalid full name %q (want owner/name)", full)
			}
			return full[:i], full[i+1:], nil
		}
	}
	return "", "", fmt.Errorf("invalid full name %q (want owner/name)", strings.TrimSpace(full))
}
