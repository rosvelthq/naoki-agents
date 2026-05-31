package publish

import (
	"context"
	"fmt"
	"strings"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	publib "naokiagents/service/core/application/usecases/tickets/codereview/publish/library"
	processcodereview "naokiagents/service/core/application/usecases/tickets/codereview/process"
	"naokiagents/service/core/domain/codereview"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/vcs"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.Response.TicketID != "" {
		_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
			TicketIDs: []string{cmd.Response.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindCodeReview),
			Action: broadcastutil.ActionPublishingResult,
		})
	}

	if cmd.Response.PRNumber > 0 && cmd.Response.InstallationID != "" {
		if err := u.postVCSReview(ctx, cmd.Response); err != nil {
			return Response{}, err
		}
	}

	var commentID string
	if cmd.Response.TicketID != "" {
		var err error
		commentID, err = u.postTrackerComment(ctx, cmd.JobID, cmd.Response)
		if err != nil {
			return Response{}, fmt.Errorf("tracker comment: %w", err)
		}
	}
	return Response{CommentID: commentID}, nil
}

func (u *UseCase) postVCSReview(ctx context.Context, result processcodereview.Response) error {
	owner, repoName, err := splitFullName(result.RepoKey)
	if err != nil {
		return err
	}
	provider, err := u.vcs.ForInstallation(ctx, result.InstallationID)
	if err != nil {
		return fmt.Errorf("resolve vcs provider: %w", err)
	}

	// Always COMMENT — the agent is the PR author and GitHub rejects
	// APPROVE/REQUEST_CHANGES from the same identity (422).
	if err := provider.CreateReview(ctx, owner, repoName, result.PRNumber, vcs.CreateReviewInput{
		State: vcs.ReviewStateCommented,
		Body:  publib.FormatReviewBody(result),
	}); err != nil {
		return fmt.Errorf("create review on %s#%d: %w", result.RepoKey, result.PRNumber, err)
	}

	if result.Verdict == codereview.VerdictApprove && u.autoMerge {
		if err := provider.MergePR(ctx, owner, repoName, result.PRNumber, vcs.MergeMethodSquash); err != nil {
			// Surface merge failures as a soft error so the worker records the
			// reason in the job note. The review comment is already durable.
			return fmt.Errorf("merge PR %s#%d: %w", result.RepoKey, result.PRNumber, err)
		}
	}
	return nil
}

func (u *UseCase) postTrackerComment(ctx context.Context, jobID string, result processcodereview.Response) (string, error) {
	thread, err := u.findOrCreateSystemThread(ctx, result.TicketID)
	if err != nil {
		return "", err
	}
	existing, _, err := u.tickets.ListMessages(ctx, thread.ID, 0, 200)
	if err != nil {
		return "", fmt.Errorf("list messages: %w", err)
	}
	for _, m := range existing {
		if publib.HasMarkerForJob(m.Message, jobID) {
			return "", nil
		}
	}
	body := publib.FormatTrackerComment(jobID, result)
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
