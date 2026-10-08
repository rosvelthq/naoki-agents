package publishticket

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/ensurepr"
	"naokiagents/service/core/application/library/execbranch"
	"naokiagents/service/core/application/library/jobenqueue"
	gitsyncbaseenqueue "naokiagents/service/core/application/library/jobenqueue/gitsyncbase"
	"naokiagents/service/core/application/library/ticketactionenqueue"
	execpayload "naokiagents/service/core/application/library/ticketeventappend/executed"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/domain/vcs"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.TicketID == "" {
		return Response{}, fmt.Errorf("ticketID is required")
	}

	t, err := u.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return Response{}, fmt.Errorf("%w: %s", ticket.ErrNotFound, cmd.TicketID)
	}

	prs, err := u.ticketPullRequests(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, err
	}

	var merged []int
	var open int
	// PRs found already merged on the platform: a retry after a publish that
	// merged but could not close the ticket finishes the job with them.
	var alreadyMerged []int
	mergePR := func(pr execpayload.PullRequestRef) (string, error) {
		owner, repoName, err := splitFullName(pr.RepoKey)
		if err != nil {
			return "", err
		}
		provider, err := u.vcs.ForInstallation(ctx, pr.InstallationID)
		if err != nil {
			return "", fmt.Errorf("resolve vcs provider for %s#%d: %w", pr.RepoKey, pr.Number, err)
		}

		// Live state from the platform is the source of truth: skip PRs already
		// merged or closed (e.g. by code-review auto-merge or manually on the
		// remote). No local state column to fall out of sync.
		live, err := provider.GetPR(ctx, owner, repoName, pr.Number)
		if err != nil {
			return "", fmt.Errorf("get PR %s#%d: %w", pr.RepoKey, pr.Number, err)
		}
		if live.State == vcs.PRStateMerged {
			alreadyMerged = append(alreadyMerged, pr.Number)
			return "", nil
		}
		if live.State == vcs.PRStateClosed {
			return "", nil
		}
		if live.State == vcs.PRStateDraft {
			return "", ErrPullRequestDraft
		}
		if live.MergeableState == vcs.PRMergeableStateDirty {
			return "", fmt.Errorf("pull request %s#%d: %w", pr.RepoKey, pr.Number, ErrPullRequestConflict)
		}
		open++

		if err := provider.MergePR(ctx, owner, repoName, pr.Number, vcs.MergeMethodSquash); err != nil {
			mergeErr := fmt.Errorf("merge PR %s#%d: %w", pr.RepoKey, pr.Number, err)
			if !cmd.SkipAutoSync && isMergeBlocked(err) {
				jobID, qerr := u.enqueueSyncThenPublish(ctx, t)
				if qerr != nil {
					return "", fmt.Errorf("%w (auto git-sync failed: %v)", mergeErr, qerr)
				}
				return jobID, nil
			}
			return "", mergeErr
		}
		merged = append(merged, pr.Number)
		return "", nil
	}

	for _, pr := range prs {
		jobID, err := mergePR(pr)
		if err != nil {
			return Response{}, err
		}
		if jobID != "" {
			return Response{TicketID: cmd.TicketID, SyncQueued: true, SyncJobID: jobID}, nil
		}
	}

	if open == 0 {
		discovered, err := u.discoverOpenPRsByBranch(ctx, cmd.TicketID)
		if err != nil {
			return Response{}, err
		}
		known := make(map[string]bool, len(prs))
		for _, pr := range prs {
			known[pullRequestKey(pr)] = true
		}
		for _, pr := range discovered {
			if known[pullRequestKey(pr)] {
				continue
			}
			jobID, err := mergePR(pr)
			if err != nil {
				return Response{}, err
			}
			if jobID != "" {
				return Response{TicketID: cmd.TicketID, SyncQueued: true, SyncJobID: jobID}, nil
			}
		}
	}

	if open == 0 {
		// Reconcile: the code is already merged but the ticket is still open
		// (an earlier publish merged and then failed to close it). Close it
		// now instead of failing every retry.
		if len(alreadyMerged) == 0 || t.Status == ticket.StatusDone || t.Status.IsFinal() {
			return Response{}, fmt.Errorf("ticket %s has %w", cmd.TicketID, ErrNoOpenPullRequest)
		}
		merged = alreadyMerged
	}

	resp := Response{TicketID: cmd.TicketID, MergedPRs: merged}

	tracker, err := u.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return resp, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return resp, fmt.Errorf("tracker %s not found", t.TicketTrackerID)
	}

	// Interactive sessions: session API owns move/teardown (ticketMove rejects
	// them). Still enqueue Actions after merge so supabase_on_merge runs.
	if t.IsInteractive() {
		occ := mergeOccurrenceKey(merged)
		jobID, err := ticketactionenqueue.AfterMerge(ctx, u.actionRuns, u.actionBinds, u.dispatch, tracker.OrganizationID, tracker.ProjectID, cmd.TicketID, occ)
		if err != nil {
			return resp, fmt.Errorf("enqueue naoki action after interactive merge: %w", err)
		}
		resp.EnqueuedActionRunJobID = jobID
		return resp, nil
	}

	// Move to DONE before enqueue so a failed action queue cannot leave git
	// merged while the ticket stays open (retry would see no open PR).
	automatic := ticket.AgenticAutomatic
	if _, err := u.ticketMove.Move(ctx, cmd.TicketID, ticket.MoveCommand{
		Status:    ticket.StatusDone,
		Substatus: string(ticket.StatusDone),
		Agentic:   &automatic,
		Actor:     ticket.Actor{Kind: ticket.ActorIdentity, Name: "publish"},
		Reason:    "manual publish: merged pull request(s)",
		// Publishing is a person's action and merging is what closes the
		// ticket, wherever it sat: a ticket worked through a session can
		// still be in BACKLOG. Final tickets (delivered, cancelled) keep the
		// state machine's rules.
		AllowAnyTransition: !t.Status.IsFinal(),
	}); err != nil {
		return resp, fmt.Errorf("ticket %s: move done after merge (reconcile manually): %w", cmd.TicketID, err)
	}
	resp.MovedToDone = true

	occ := mergeOccurrenceKey(merged)
	if jobID, err := ticketactionenqueue.AfterMerge(ctx, u.actionRuns, u.actionBinds, u.dispatch, tracker.OrganizationID, tracker.ProjectID, cmd.TicketID, occ); err != nil {
		return resp, fmt.Errorf("enqueue naoki action after merge (ticket already done): %w", err)
	} else {
		resp.EnqueuedActionRunJobID = jobID
	}
	return resp, nil
}

func mergeOccurrenceKey(merged []int) string {
	parts := make([]string, 0, len(merged))
	for _, n := range merged {
		parts = append(parts, fmt.Sprintf("%d", n))
	}
	return "merge:" + strings.Join(parts, "+")
}

// isMergeBlocked detects GitHub (and similar) "cannot merge yet" failures —
// typically 405 / not mergeable when the head is behind or has conflicts.
func isMergeBlocked(err error) bool {
	if err == nil {
		return false
	}
	var notMerged *vcs.PullRequestNotMergedError
	if errors.As(err, &notMerged) {
		return isMergeBlockedMessage(notMerged.Message)
	}
	return isMergeBlockedMessage(err.Error())
}

func isMergeBlockedMessage(message string) bool {
	s := strings.ToLower(message)
	return strings.Contains(s, "merge conflict") ||
		strings.Contains(s, "not mergeable") ||
		strings.Contains(s, "405") ||
		strings.Contains(s, "method not allowed") ||
		strings.Contains(s, "pull request is not mergeable")
}

func pullRequestKey(pr execpayload.PullRequestRef) string {
	return fmt.Sprintf("%s#%d", pr.RepoKey, pr.Number)
}

// enqueueSyncThenPublish queues GIT_SYNC_BASE with publish_after so the worker
// re-enters Publish after a clean sync (RUC: sequencing stays in the worker).
func (u *UseCase) enqueueSyncThenPublish(ctx context.Context, t *ticket.Ticket) (string, error) {
	if u.dispatch == nil {
		return "", fmt.Errorf("job dispatch not configured")
	}
	orgID := t.OrganizationID
	projectID := ""
	tracker, err := u.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return "", fmt.Errorf("get tracker: %w", err)
	}
	if tracker != nil {
		projectID = tracker.ProjectID
		if orgID == "" {
			orgID = tracker.OrganizationID
		}
	}
	stored, err := u.dispatch.Enqueue(ctx, gitsyncbaseenqueue.JobRequest{
		JobConfiguration: jobenqueue.JobConfiguration{OrgID: orgID},
		TicketID:         t.ID,
		ProjectID:        projectID,
		PublishAfter:     true,
	})
	if err != nil {
		return "", err
	}
	if len(stored) == 0 {
		return "", fmt.Errorf("no job returned")
	}
	return stored[0].ID, nil
}

// ticketPullRequests derives the ticket's pull requests from the append-only
// event log. Every EXECUTION publish records an EXECUTED event whose payload
// carries the PRs it opened (repo, number, url, installation), so the ticket's
// PRs are computed by folding those events — deduped by (repo, number), newest
// coordinates winning — rather than kept in a separate synced table.
func (u *UseCase) ticketPullRequests(ctx context.Context, ticketID string) ([]execpayload.PullRequestRef, error) {
	const pageSize = 100
	seen := map[string]bool{}
	var out []execpayload.PullRequestRef

	for offset := 0; ; offset += pageSize {
		// ListByTicket returns newest first, so the first sighting of a PR is
		// its most recent record.
		events, total, err := u.events.ListByTicket(ctx, ticketID, offset, pageSize)
		if err != nil {
			return nil, fmt.Errorf("list ticket events: %w", err)
		}
		for _, e := range events {
			if e.Kind != ticketevent.KindExecuted {
				continue
			}
			p, err := execpayload.DecodePayload(e.Payload)
			if err != nil {
				return nil, fmt.Errorf("decode executed payload (event %s): %w", e.ID, err)
			}
			for _, ref := range p.PullRequests {
				if ref.RepoKey == "" || ref.Number == 0 {
					continue
				}
				key := fmt.Sprintf("%s#%d", ref.RepoKey, ref.Number)
				if seen[key] {
					continue
				}
				seen[key] = true
				out = append(out, ref)
			}
		}
		if len(events) == 0 || offset+len(events) >= total {
			break
		}
	}

	// Interactive sessions open their PR via ensurepr and record no EXECUTED
	// event, so the log yields nothing for them. Fall back to discovering the
	// ticket's open PR live, by its deterministic branch, across the project's
	// linked repositories.
	if len(out) == 0 {
		return u.discoverOpenPRsByBranch(ctx, ticketID)
	}
	return out, nil
}

// discoverOpenPRsByBranch locates a ticket's open PR(s) directly on the provider
// by the deterministic execution branch (execbranch.Name), scanning every repo
// linked to the ticket's project. Used when no EXECUTED event recorded the PR.
func (u *UseCase) discoverOpenPRsByBranch(ctx context.Context, ticketID string) ([]execpayload.PullRequestRef, error) {
	t, err := u.tickets.GetByID(ctx, ticketID)
	if err != nil {
		return nil, fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return nil, nil
	}
	tracker, err := u.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return nil, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil || tracker.ProjectID == "" {
		return nil, nil
	}
	rows, err := u.links.ListByProjectWithRepo(ctx, tracker.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("list repository links: %w", err)
	}

	branch := execbranch.Name(ticketID)
	var out []execpayload.PullRequestRef
	for _, row := range rows {
		owner, name, err := execbranch.SplitFullName(row.Repository.FullName)
		if err != nil {
			continue
		}
		instRID := row.Repository.InstallationRID
		if instRID == "" {
			if inst, ierr := u.installations.GetByID(ctx, row.Repository.InstallationID); ierr == nil && inst != nil {
				instRID = inst.InstallationRID
			}
		}
		if instRID == "" {
			continue
		}
		provider, err := u.vcs.ForInstallation(ctx, instRID)
		if err != nil {
			continue
		}
		pr, err := ensurepr.FindOpen(ctx, provider, owner, name, branch)
		if err != nil || pr == nil {
			continue
		}
		out = append(out, execpayload.PullRequestRef{
			RepoKey:        row.Repository.FullName,
			Number:         pr.Number,
			URL:            pr.HTMLURL,
			InstallationID: instRID,
		})
	}
	return out, nil
}

func splitFullName(full string) (owner, name string, err error) {
	full = strings.TrimSpace(full)
	i := strings.IndexByte(full, '/')
	if i <= 0 || i >= len(full)-1 {
		return "", "", fmt.Errorf("invalid repo full name %q (want owner/name)", full)
	}
	return full[:i], full[i+1:], nil
}
