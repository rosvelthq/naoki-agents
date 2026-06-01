package publish

import (
	"context"
	"fmt"
	"strings"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	publib "naokiagents/service/core/application/usecases/tickets/codereview/publish/library"
	"naokiagents/service/core/domain/codereview"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/vcs"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.TicketID != "" {
		_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
			TicketIDs: []string{cmd.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindCodeReview),
			Action: broadcastutil.ActionPublishingResult,
		})
	}

	if cmd.PRNumber > 0 && cmd.InstallationID != "" {
		if err := u.postVCSReview(ctx, cmd); err != nil {
			return Response{}, err
		}
	}

	var commentID string
	if cmd.TicketID != "" {
		var err error
		commentID, err = u.postTrackerComment(ctx, cmd)
		if err != nil {
			return Response{}, fmt.Errorf("tracker comment: %w", err)
		}
	}
	return Response{CommentID: commentID}, nil
}

func (u *UseCase) postVCSReview(ctx context.Context, cmd Command) error {
	owner, repoName, err := splitFullName(cmd.RepoKey)
	if err != nil {
		return err
	}
	provider, err := u.vcs.ForInstallation(ctx, cmd.InstallationID)
	if err != nil {
		return fmt.Errorf("resolve vcs provider: %w", err)
	}

	// Always COMMENT — the agent is the PR author and GitHub rejects
	// APPROVE/REQUEST_CHANGES from the same identity (422).
	if err := provider.CreateReview(ctx, owner, repoName, cmd.PRNumber, vcs.CreateReviewInput{
		State: vcs.ReviewStateCommented,
		Body:  publib.FormatReviewBody(cmd.Score, cmd.Verdict, cmd.Review),
	}); err != nil {
		return fmt.Errorf("create review on %s#%d: %w", cmd.RepoKey, cmd.PRNumber, err)
	}

	if cmd.Verdict == codereview.VerdictApprove && u.autoMerge {
		if err := provider.MergePR(ctx, owner, repoName, cmd.PRNumber, vcs.MergeMethodSquash); err != nil {
			return fmt.Errorf("merge PR %s#%d: %w", cmd.RepoKey, cmd.PRNumber, err)
		}
	}
	return nil
}

func (u *UseCase) postTrackerComment(ctx context.Context, cmd Command) (string, error) {
	thread, err := u.findOrCreateSystemThread(ctx, cmd.TicketID)
	if err != nil {
		return "", err
	}
	existing, _, err := u.tickets.ListMessages(ctx, thread.ID, 0, 200)
	if err != nil {
		return "", fmt.Errorf("list messages: %w", err)
	}
	for _, m := range existing {
		if publib.HasMarkerForJob(m.Message, cmd.JobID) {
			return "", nil
		}
	}
	body := publib.FormatTrackerComment(cmd.JobID, cmd.Verdict, cmd.Score, cmd.PRNumber, cmd.RepoKey, cmd.Review)
	id, _, err := u.tickets.CreateMessage(ctx, ticket.Message{
		ThreadID: thread.ID,
		Author:   ticket.AuthorAgent,
		Message:  body,
	})
	if err != nil {
		return "", fmt.Errorf("create message: %w", err)
	}
	return id, nil
}

func (u *UseCase) findOrCreateSystemThread(ctx context.Context, ticketID string) (ticket.Thread, error) {
	threads, _, err := u.tickets.ListThreads(ctx, ticketID, 0, 100)
	if err != nil {
		return ticket.Thread{}, fmt.Errorf("list threads: %w", err)
	}
	for _, th := range threads {
		if th.Type == ticket.ThreadSystem {
			return th, nil
		}
	}
	newThread := ticket.Thread{TicketID: ticketID, Type: ticket.ThreadSystem}
	id, err := u.tickets.CreateThread(ctx, newThread)
	if err != nil {
		return ticket.Thread{}, fmt.Errorf("create system thread: %w", err)
	}
	newThread.ID = id
	return newThread, nil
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
