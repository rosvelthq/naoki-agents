package publish

import (
	"context"
	"fmt"
	"strings"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	publib "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/publish/library"
	"naokiagents/service/core/domain/codereview"
	"naokiagents/service/core/domain/job"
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

	return Response{}, nil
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
