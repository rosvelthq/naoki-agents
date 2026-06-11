package publish

import (
	"context"
	"errors"
	"fmt"
	"strings"

	publishlib "naokiagents/service/core/application/usecases/tickets/execution/publish/library"
	execrepo "naokiagents/service/core/application/usecases/tickets/execution/library"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/interfaces"
	codereviewenqueue "naokiagents/service/core/application/library/jobenqueue/codereview"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	att := cmd.Attempt
	if att.ID == "" {
		return Response{}, errors.New("publishexecution: result attempt has no ID")
	}
	if att.TicketID == "" {
		return Response{}, errors.New("publishexecution: result attempt has no TicketID")
	}

	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: []string{att.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindExecution),
		Action: broadcastutil.ActionPublishingResult,
	})

	t, err := u.tickets.GetByID(ctx, att.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("get ticket %s: %w", att.TicketID, err)
	}
	if t == nil {
		return Response{}, fmt.Errorf("ticket %s not found", att.TicketID)
	}

	resp := Response{}
	if att.Status == ticketexecution.StatusSucceeded {
		opened, err := u.openPRs(ctx, cmd.Outcomes, cmd.PublishRoutes, cmd.Attempt, t.Name, cmd.FinalMessage)
		if err != nil {
			return Response{}, err
		}
		resp.PRs = opened

		crIDs, err := u.enqueueCodeReviews(ctx, att, cmd.Outcomes, cmd.PublishRoutes, opened)
		if err != nil {
			return Response{}, err
		}
		resp.EnqueuedCodeReviewIDs = crIDs
		if len(crIDs) > 0 {
			if err := u.markCodeReviewQueued(ctx, t, att.TicketID); err != nil {
				return Response{}, err
			}
		}
	}

	return resp, nil
}

func (u *UseCase) markCodeReviewQueued(ctx context.Context, t *ticket.Ticket, ticketID string) error {
	if u.ticketMove == nil {
		return fmt.Errorf("publishexecution: TicketMoveService is required")
	}
	tracker, err := u.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return fmt.Errorf("tracker not found: %s", t.TicketTrackerID)
	}
	queued := ticket.AgenticQueued
	if _, err := u.ticketMove.Move(ctx, tracker.OrganizationID, ticketID, ticket.MoveCommand{
		Status:    ticket.StatusInReview,
		Substatus: string(ticket.StatusInReview),
		Agentic:   &queued,
		Actor:     ticket.Actor{Kind: ticket.ActorBot, Name: string(job.KindExecution)},
		Reason:    "code review job enqueued",
	}); err != nil {
		return fmt.Errorf("ticket %s: move code review queued: %w", ticketID, err)
	}
	return nil
}

func (u *UseCase) openPRs(ctx context.Context, outcomes []ticketexecution.WorkspaceOutcome, routes []WorkspacePublishRoute, att ticketexecution.Attempt, ticketTitle, finalMessage string) ([]PublishedPR, error) {
	routeByRepo := publishlib.RoutesByRepository(routes)
	var opened []PublishedPR
	for _, o := range outcomes {
		if !o.HasDelta() {
			continue
		}
		route, ok := routeByRepo[o.RepositoryID]
		if !ok {
			return opened, fmt.Errorf("publishexecution: no publish route for repository %s", o.RepositoryID)
		}
		num, url, err := u.openOrUpdatePR(ctx, route, o, att, ticketTitle, finalMessage)
		if err != nil {
			return opened, fmt.Errorf("open PR for %s: %w", route.RepoKey, err)
		}
		opened = append(opened, PublishedPR{
			RepoKey:   route.RepoKey,
			Number:    num,
			URL:       url,
			OutcomeID: o.ID,
		})
	}
	return opened, nil
}

func (u *UseCase) openOrUpdatePR(
	ctx context.Context,
	route WorkspacePublishRoute,
	o ticketexecution.WorkspaceOutcome,
	att ticketexecution.Attempt,
	ticketTitle, finalMessage string,
) (int, string, error) {
	if route.RepoKey == "" || route.InstallationID == "" {
		return 0, "", errors.New("publishexecution: route missing RepoKey or InstallationID")
	}
	owner, name, err := execrepo.SplitFullName(route.RepoKey)
	if err != nil {
		return 0, "", err
	}

	provider, err := u.vcs.ForInstallation(ctx, route.InstallationID)
	if err != nil {
		return 0, "", fmt.Errorf("resolve vcs provider: %w", err)
	}

	body := publishlib.FormatPR(att, o, ticketTitle, finalMessage)
	title := fmt.Sprintf("[naoki] %s", strings.TrimSpace(ticketTitle))

	if o.PRNumber != nil && *o.PRNumber > 0 {
		num := *o.PRNumber
		if err := provider.UpdatePR(ctx, owner, name, num, vcs.UpdatePRInput{
			Body: &body,
		}); err != nil {
			return 0, "", &output.ProviderError{Err: fmt.Errorf("update PR #%d: %w", num, err)}
		}
		return num, fmt.Sprintf("https://github.com/%s/pull/%d", route.RepoKey, num), nil
	}

	pr, err := provider.CreatePR(ctx, owner, name, vcs.CreatePRInput{
		Title:      title,
		Body:       body,
		HeadBranch: o.BranchName,
		BaseBranch: route.BaseBranch,
	})
	if err != nil {
		return 0, "", &output.ProviderError{Err: err}
	}
	return pr.Number, pr.HTMLURL, nil
}

func (u *UseCase) enqueueCodeReviews(
	ctx context.Context,
	att ticketexecution.Attempt,
	outcomes []ticketexecution.WorkspaceOutcome,
	routes []WorkspacePublishRoute,
	opened []PublishedPR,
) ([]string, error) {
	if u.dispatch == nil || len(opened) == 0 {
		return nil, nil
	}
	routeByRepoID := publishlib.RoutesByRepository(routes)
	routeByRepoKey := publishlib.RoutesByRepoKey(routes)

	reqs := make([]interfaces.JobEnqueueRequest, 0, len(opened))
	for _, pr := range opened {
		route, ok := routeByRepoKey[pr.RepoKey]
		if !ok {
			for _, o := range outcomes {
				if o.ID == pr.OutcomeID {
					route, ok = routeByRepoID[o.RepositoryID]
					break
				}
			}
		}
		if !ok || route.InstallationID == "" {
			return nil, fmt.Errorf("missing VCS route for PR %d (repo %s)", pr.Number, pr.RepoKey)
		}
		reqs = append(reqs, codereviewenqueue.JobRequest{
			InstallationID: route.InstallationID,
			RepoFullName:   pr.RepoKey,
			PRNumber:       pr.Number,
			TicketID:       att.TicketID,
			AttemptID:      att.ID,
		})
	}
	stored, err := u.dispatch.Enqueue(ctx, reqs...)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(stored))
	for i, j := range stored {
		ids[i] = j.ID
	}
	return ids, nil
}
