package publish

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	processcodereview "naokiagents/service/core/application/usecases/tickets/codereview/process"
	processexecution "naokiagents/service/core/application/usecases/tickets/execution/process"
	broadcastutil "naokiagents/service/core/application/utilities/broadcast"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

type Command struct {
	interfaces.UseCaseBaseCommand

	// JobID is log context only — the marker keys off the attempt ID,
	// which is durable across retries.
	JobID string

	// Result.Attempt + Outcomes + PublishRoutes carry everything publish needs.
	Result processexecution.Result
}

// PublishedPR records one PR opened (or pre-existing) for an outcome.
type PublishedPR struct {
	RepoKey   string
	Number    int
	URL       string
	OutcomeID string
}

type Response struct {
	interfaces.UseCaseBaseResult

	// PRs is the per-repo set of opened-or-updated PRs, in outcome
	// order. Empty when no outcome had a delta.
	PRs []PublishedPR

	// CommentID is the SYSTEM-thread comment posted to the tracker.
	// Empty when an existing-marker comment was reused.
	CommentID string

	// EnqueuedCodeReviewIDs is the CODE_REVIEW job enqueued for each
	// PR opened (one per PR). Empty when execution did not succeed or
	// no PRs were opened.
	EnqueuedCodeReviewIDs []string
}

// UseCase opens one PR per delta-bearing workspace outcome, posts a
// single tracker comment summarizing the attempt, and enqueues one
// CODE_REVIEW job per opened PR.
//
// Bail-fast policy: a per-repo provider failure aborts publish and
// surfaces ProviderError so the worker classifies the job UNWORKABLE.
// Already-opened PRs from earlier iterations of the loop persist; the
// next attempt opens any missing ones.
//
type UseCase struct {
	tickets    output.TicketRepository
	trackers   output.TicketTrackerRepository
	vcs        output.VCSProviderRegistry
	queue      output.JobQueue
	broadcast interfaces.BroadcastService
	ticketMove     ticketmove.TicketMoveService
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	vcs output.VCSProviderRegistry,
	queue output.JobQueue,
	broadcast interfaces.BroadcastService,
	ticketMove ticketmove.TicketMoveService,
) *UseCase {
	return &UseCase{
		tickets:    tickets,
		trackers:   trackers,
		vcs:        vcs,
		queue:      queue,
		broadcast:  broadcast,
		ticketMove:      ticketMove,
	}
}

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

		// Enqueue one CODE_REVIEW job per opened PR. Each payload embeds
		// the full VCS routing so the review worker needs no extra lookups.
		crIDs, err := u.enqueueCodeReviews(ctx, att, cmd.Result, opened)
		if err != nil {
			return Response{}, err
		}
		resp.EnqueuedCodeReviewIDs = crIDs
		if len(crIDs) > 0 && u.ticketMove != nil {
			tracker, err := u.trackers.GetByID(ctx, t.TicketTrackerID)
			if err != nil {
				return Response{}, fmt.Errorf("get tracker: %w", err)
			}
			if tracker == nil {
				return Response{}, fmt.Errorf("tracker not found: %s", t.TicketTrackerID)
			}
			queued := ticket.AgenticQueued
			if _, err := u.ticketMove.Move(ctx, tracker.OrganizationID, att.TicketID, ticket.MoveCommand{
				Status:    ticket.StatusInReview,
				Substatus: string(ticket.StatusInReview),
				Agentic:   &queued,
				Actor:     ticket.Actor{Kind: ticket.ActorBot, Name: string(job.KindExecution)},
				Reason:    "code review job enqueued",
			}); err != nil {
				return Response{}, fmt.Errorf("ticket %s: move code review queued: %w", att.TicketID, err)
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

// openPRs iterates each outcome with a delta and opens (or updates)
// the PR for that workspace. Bails on the first provider failure to
// avoid a partial-publish state where some repos shipped and others
// did not.
func (u *UseCase) openPRs(ctx context.Context, r processexecution.Result, ticketTitle string) ([]PublishedPR, error) {
	if len(r.Outcomes) != len(r.PublishRoutes) {
		return nil, fmt.Errorf("publishexecution: outcomes/routes length mismatch (%d vs %d)",
			len(r.Outcomes), len(r.PublishRoutes))
	}
	var opened []PublishedPR
	for i := range r.Outcomes {
		o := r.Outcomes[i]
		if !o.HasDelta() {
			continue
		}
		route := r.PublishRoutes[i]
		num, url, err := u.openOrUpdatePR(ctx, route, o, r.Attempt, ticketTitle, r.FinalMessage)
		if err != nil {
			return opened, fmt.Errorf("open PR for %s: %w", route.RepoKey, err)
		}
		// PR number is stamped onto the tkt_events EXECUTED payload via
		// apply (in the new flow); no separate per-workspace row to update.
		opened = append(opened, PublishedPR{
			RepoKey:   route.RepoKey,
			Number:    num,
			URL:       url,
			OutcomeID: o.ID,
		})
	}
	return opened, nil
}

// openOrUpdatePR opens a draft PR or updates the existing one keyed off
// the outcome's PRNumber.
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
	owner, name, err := splitFullName(route.RepoKey)
	if err != nil {
		return 0, "", err
	}

	provider, err := u.vcs.ForInstallation(ctx, route.InstallationID)
	if err != nil {
		return 0, "", fmt.Errorf("resolve vcs provider: %w", err)
	}

	body := FormatPR(att, o, ticketTitle, finalMessage)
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

// postTrackerComment posts a SYSTEM-thread comment. Idempotent on the
// attempt-ID marker.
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
		if HasMarkerForAttempt(m.Message, att.ID) {
			return "", nil
		}
	}
	refs := make([]PRRef, len(prs))
	for i, p := range prs {
		refs[i] = PRRef{RepoKey: p.RepoKey, Number: p.Number, URL: p.URL}
	}
	body := FormatTrackerComment(att, finalMessage, refs)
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

// findOrCreateSystemThread mirrors the evaluation/publish helper.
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

// enqueueCodeReviews creates one CODE_REVIEW job per opened PR. The payload
// embeds all VCS routing so the review worker can fetch the diff without
// any additional DB lookups. Idempotency key: attempt:<id>:code_review:pr:<n>
// — unique per (attempt, PR) so fan-out across N repos is safe.
func (u *UseCase) enqueueCodeReviews(
	ctx context.Context,
	att ticketexecution.Attempt,
	r processexecution.Result,
	opened []PublishedPR,
) ([]string, error) {
	if u.queue == nil || len(opened) == 0 {
		return nil, nil
	}
	// Build a route index keyed by OutcomeID for O(1) lookup.
	routeByOutcome := make(map[string]processexecution.WorkspacePublishRoute, len(r.Outcomes))
	for i, o := range r.Outcomes {
		if i < len(r.PublishRoutes) {
			routeByOutcome[o.ID] = r.PublishRoutes[i]
		}
	}

	var ids []string
	for _, pr := range opened {
		route, ok := routeByOutcome[pr.OutcomeID]
		if !ok {
			// Fallback: use PR's own RepoKey if route lookup fails.
			route = processexecution.WorkspacePublishRoute{
				RepoKey:        pr.RepoKey,
				InstallationID: "",
			}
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

func splitFullName(full string) (owner, name string, err error) {
	for i := 0; i < len(full); i++ {
		if full[i] == '/' {
			if i == 0 || i == len(full)-1 {
				return "", "", fmt.Errorf("invalid full name %q (want owner/name)", full)
			}
			return full[:i], full[i+1:], nil
		}
	}
	return "", "", fmt.Errorf("invalid full name %q (want owner/name)", full)
}
