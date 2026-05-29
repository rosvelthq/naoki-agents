package publish

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	publishlib "naokiagents/service/core/application/usecases/tickets/execution/publish/library"
	processcodereview "naokiagents/service/core/application/usecases/tickets/codereview/process"
	execreponame "naokiagents/service/core/application/usecases/tickets/execution/library/reponame"
	processexecution "naokiagents/service/core/application/usecases/tickets/execution/process"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	att := cmd.Result.Attempt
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
		opened, err := u.openPRs(ctx, cmd.Result, t.Name)
		if err != nil {
			return Response{}, err
		}
		resp.PRs = opened

		crIDs, err := u.enqueueCodeReviews(ctx, att, cmd.Result, opened)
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

	commentID, err := u.postTrackerComment(ctx, att, cmd.Result.FinalMessage, resp.PRs)
	if err != nil {
		return Response{}, fmt.Errorf("tracker comment: %w", err)
	}
	resp.CommentID = commentID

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

func (u *UseCase) openPRs(ctx context.Context, r processexecution.Result, ticketTitle string) ([]PublishedPR, error) {
	routeByRepo := publishlib.RoutesByRepository(r)
	var opened []PublishedPR
	for _, o := range r.Outcomes {
		if !o.HasDelta() {
			continue
		}
		route, ok := routeByRepo[o.RepositoryID]
		if !ok {
			return opened, fmt.Errorf("publishexecution: no publish route for repository %s", o.RepositoryID)
		}
		num, url, err := u.openOrUpdatePR(ctx, route, o, r.Attempt, ticketTitle, r.FinalMessage)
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
	route processexecution.WorkspacePublishRoute,
	o ticketexecution.WorkspaceOutcome,
	att ticketexecution.Attempt,
	ticketTitle, finalMessage string,
) (int, string, error) {
	if route.RepoKey == "" || route.InstallationID == "" {
		return 0, "", errors.New("publishexecution: route missing RepoKey or InstallationID")
	}
	owner, name, err := execreponame.SplitFullName(route.RepoKey)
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

func (u *UseCase) postTrackerComment(ctx context.Context, att ticketexecution.Attempt, finalMessage string, prs []PublishedPR) (string, error) {
	thread, err := u.findOrCreateSystemThread(ctx, att.TicketID)
	if err != nil {
		return "", err
	}
	existing, _, err := u.tickets.ListMessages(ctx, thread.ID, 0, 200)
	if err != nil {
		return "", fmt.Errorf("list messages: %w", err)
	}
	for _, m := range existing {
		if publishlib.HasMarkerForAttempt(m.Message, att.ID) {
			return "", nil
		}
	}
	refs := make([]publishlib.PRRef, len(prs))
	for i, p := range prs {
		refs[i] = publishlib.PRRef{RepoKey: p.RepoKey, Number: p.Number, URL: p.URL}
	}
	body := publishlib.FormatTrackerComment(att, finalMessage, refs)
	id, _, err := u.tickets.CreateMessage(ctx, ticket.Message{
		ThreadID:  thread.ID,
		AccountID: nil,
		Author:    ticket.AuthorAgent,
		Message:   body,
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

func (u *UseCase) enqueueCodeReviews(
	ctx context.Context,
	att ticketexecution.Attempt,
	r processexecution.Result,
	opened []PublishedPR,
) ([]string, error) {
	if u.queue == nil || len(opened) == 0 {
		return nil, nil
	}
	routeByRepoID := publishlib.RoutesByRepository(r)
	routeByRepoKey := publishlib.RoutesByRepoKey(r)

	var ids []string
	for _, pr := range opened {
		route, ok := routeByRepoKey[pr.RepoKey]
		if !ok {
			for _, o := range r.Outcomes {
				if o.ID == pr.OutcomeID {
					route, ok = routeByRepoID[o.RepositoryID]
					break
				}
			}
		}
		if !ok || route.InstallationID == "" {
			return ids, fmt.Errorf("missing VCS route for PR %d (repo %s)", pr.Number, pr.RepoKey)
		}
		payloadBytes, err := json.Marshal(processcodereview.Payload{
			InstallationID: route.InstallationID,
			RepoFullName:   pr.RepoKey,
			PRNumber:       pr.Number,
			TicketID:       att.TicketID,
			AttemptID:      att.ID,
		})
		if err != nil {
			return ids, fmt.Errorf("marshal CODE_REVIEW payload for pr %d: %w", pr.Number, err)
		}
		idem := fmt.Sprintf("attempt:%s:code_review:pr:%d", att.ID, pr.Number)
		j, err := job.New(job.KindCodeReview, payloadBytes, idem)
		if err != nil {
			return ids, fmt.Errorf("construct CODE_REVIEW job for pr %d: %w", pr.Number, err)
		}
		stored, err := u.queue.Enqueue(ctx, *j)
		if err != nil {
			return ids, fmt.Errorf("enqueue CODE_REVIEW job for pr %d: %w", pr.Number, err)
		}
		ids = append(ids, stored.ID)
	}
	return ids, nil
}
