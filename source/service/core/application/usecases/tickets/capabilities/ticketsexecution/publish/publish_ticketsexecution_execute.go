package publish

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/library/ensurepr"
	"naokiagents/service/core/application/library/execbranch"
	"naokiagents/service/core/application/library/gitensure"
	"naokiagents/service/core/application/library/jobenqueue"
	codereviewenqueue "naokiagents/service/core/application/library/jobenqueue/codereview"
	gitsyncbaseenqueue "naokiagents/service/core/application/library/jobenqueue/gitsyncbase"
	dependencyanalyzer "naokiagents/service/core/application/services/dependencyanalyzer"
	publishlib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/publish/library"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// Execute publishes a finished attempt. When it fails after opening some pull
// requests, the response carries them next to the error.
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
		if err := u.ensureBranchesNotBehind(ctx, att.TicketID, cmd.Outcomes, cmd.PublishRoutes); err != nil {
			return Response{}, err
		}
		opened, err := u.openPRs(ctx, cmd.Outcomes, cmd.PublishRoutes, cmd.Attempt, t.Name, cmd.FinalMessage)
		// From here on an error still returns the pull requests created or
		// targeted for update, so the caller can tell which ones to check.
		resp.PRs = opened
		if err != nil {
			return resp, err
		}

		if blocked, note, err := u.runPostPublishCheck(ctx, cmd, t, opened); err != nil {
			return resp, err
		} else if blocked {
			resp.PostPublishBlocked = true
			resp.PostPublishNote = note
			return resp, nil
		}

		// Naoki Actions (supabase apply) enqueue on merge/accept — not here.
		// Publish only opens the PR; applying to the linked project before merge
		// would desync git and DB.

		if !u.codeReviewEnabled || t.IsInteractive() {
			// Automated review disabled (or interactive session): leave the PR(s)
			// open and move the ticket to IN_REVIEW for a manual accept.
			if len(opened) > 0 && !t.IsInteractive() {
				if err := u.markInReviewManual(ctx, t, att.TicketID); err != nil {
					return resp, err
				}
			}
			return resp, nil
		}

		crIDs, err := u.enqueueCodeReviews(ctx, att, cmd.Outcomes, cmd.PublishRoutes, opened)
		if err != nil {
			return resp, err
		}
		resp.EnqueuedCodeReviewIDs = crIDs
		if len(crIDs) > 0 {
			if err := u.markCodeReviewQueued(ctx, t, att.TicketID); err != nil {
				return resp, err
			}
		}
	}

	return resp, nil
}

func (u *UseCase) runPostPublishCheck(
	ctx context.Context,
	cmd Command,
	t *ticket.Ticket,
	opened []PublishedPR,
) (blocked bool, note string, err error) {
	if u.deps == nil {
		return false, "", nil
	}
	shipped := publishlib.ShippedPathsFromOutcomes(cmd.Outcomes)
	if len(shipped) == 0 {
		return false, "", nil
	}
	tracker, err := u.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return false, "", fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return false, "", fmt.Errorf("tracker not found: %s", t.TicketTrackerID)
	}
	blocker, err := u.deps.PostPublishCheck(ctx, t.ID, cmd.JobID, shipped)
	if err != nil {
		return false, "", err
	}
	if blocker == nil {
		return false, "", nil
	}
	note = fmt.Sprintf("blocked by ticket %s: %s", blocker.BlockerTicketID, blocker.Reason)
	if err := u.annotatePRsDependencyBlock(ctx, cmd, t.Name, opened, blocker); err != nil {
		return true, note, err
	}
	return true, note, nil
}

func (u *UseCase) annotatePRsDependencyBlock(
	ctx context.Context,
	cmd Command,
	ticketTitle string,
	opened []PublishedPR,
	blocker *dependencyanalyzer.DetectedBlocker,
) error {
	if len(opened) == 0 || blocker == nil {
		return nil
	}
	routeByRepo := publishlib.RoutesByRepoKey(cmd.PublishRoutes)
	for _, pr := range opened {
		route, ok := routeByRepo[pr.RepoKey]
		if !ok || route.InstallationID == "" {
			continue
		}
		owner, name, err := execbranch.SplitFullName(route.RepoKey)
		if err != nil {
			return err
		}
		provider, err := u.vcs.ForInstallation(ctx, route.InstallationID)
		if err != nil {
			return fmt.Errorf("resolve vcs provider: %w", err)
		}
		var outcome *ticketexecution.WorkspaceOutcome
		for i := range cmd.Outcomes {
			if cmd.Outcomes[i].ID == pr.OutcomeID {
				outcome = &cmd.Outcomes[i]
				break
			}
		}
		if outcome == nil {
			continue
		}
		body := publishlib.FormatPR(cmd.Attempt, *outcome, ticketTitle, cmd.FinalMessage)
		body = publishlib.AppendDependencyBlockNote(body, blocker.BlockerTicketID, blocker.Reason)
		if err := provider.UpdatePR(ctx, owner, name, pr.Number, vcs.UpdatePRInput{Body: &body}); err != nil {
			return &output.ProviderError{Err: fmt.Errorf("update PR #%d dependency note: %w", pr.Number, err)}
		}
	}
	return nil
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
	if _, err := u.ticketMove.Move(ctx, ticketID, ticket.MoveCommand{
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

// markInReviewManual moves the ticket to IN_REVIEW with no agentic tag, used
// when automated code review is disabled and the PR awaits a manual accept.
func (u *UseCase) markInReviewManual(ctx context.Context, t *ticket.Ticket, ticketID string) error {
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
	if _, err := u.ticketMove.Move(ctx, ticketID, ticket.MoveCommand{
		Status:    ticket.StatusInReview,
		Substatus: string(ticket.StatusInReview),
		Actor:     ticket.Actor{Kind: ticket.ActorBot, Name: string(job.KindExecution)},
		Reason:    "code review disabled; awaiting manual accept",
	}); err != nil {
		return fmt.Errorf("ticket %s: move in review (manual): %w", ticketID, err)
	}
	return nil
}

// ensureBranchesNotBehind fails publish when the exec head is behind its base.
// When dispatch is wired it auto-enqueues GIT_SYNC_BASE (no user CTA) and still
// fails this attempt so PRs are not opened while dirty (W3809 D1/D8).
func (u *UseCase) ensureBranchesNotBehind(ctx context.Context, ticketID string, outcomes []ticketexecution.WorkspaceOutcome, routes []WorkspacePublishRoute) error {
	if u.vcs == nil {
		return nil
	}
	routeByRepo := publishlib.RoutesByRepository(routes)
	for _, o := range outcomes {
		if !o.HasDelta() {
			continue
		}
		route, ok := routeByRepo[o.RepositoryID]
		if !ok {
			continue
		}
		if route.InstallationID == "" || route.RepoKey == "" || route.BaseBranch == "" {
			continue
		}
		head := strings.TrimSpace(o.BranchName)
		if head == "" {
			continue
		}
		provider, err := u.vcs.ForInstallation(ctx, route.InstallationID)
		if err != nil {
			return fmt.Errorf("publishexecution: vcs for %s: %w", route.RepoKey, err)
		}
		owner, name, err := execbranch.SplitFullName(route.RepoKey)
		if err != nil {
			return fmt.Errorf("publishexecution: repo %s: %w", route.RepoKey, err)
		}
		det, err := gitensure.DetectRemote(ctx, provider, owner, name, route.BaseBranch, head)
		if err != nil {
			if ge := gitensure.AsError(err); ge != nil {
				return ge
			}
			return fmt.Errorf("publishexecution: detect behind %s: %w", route.RepoKey, err)
		}
		if det.Code == gitensure.CodeBranchBehind {
			msg := fmt.Sprintf("%s is behind %s", det.Head, det.Base)
			if jobID, qerr := u.enqueueGitSyncBase(ctx, ticketID); qerr != nil {
				return &gitensure.Error{
					Code:    gitensure.CodeBranchBehind,
					Message: fmt.Sprintf("%s (auto git-sync failed: %v)", msg, qerr),
				}
			} else if jobID != "" {
				msg = fmt.Sprintf("%s; GIT_SYNC_BASE enqueued (%s)", msg, jobID)
			}
			return &gitensure.Error{
				Code:    gitensure.CodeBranchBehind,
				Message: msg,
			}
		}
	}
	return nil
}

func (u *UseCase) enqueueGitSyncBase(ctx context.Context, ticketID string) (string, error) {
	if u.dispatch == nil || strings.TrimSpace(ticketID) == "" {
		return "", nil
	}
	t, err := u.tickets.GetByID(ctx, ticketID)
	if err != nil {
		return "", fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return "", fmt.Errorf("ticket %s not found", ticketID)
	}
	orgID := t.OrganizationID
	projectID := ""
	if u.trackers != nil {
		tracker, terr := u.trackers.GetByID(ctx, t.TicketTrackerID)
		if terr != nil {
			return "", fmt.Errorf("get tracker: %w", terr)
		}
		if tracker != nil {
			projectID = tracker.ProjectID
			if orgID == "" {
				orgID = tracker.OrganizationID
			}
		}
	}
	stored, err := u.dispatch.Enqueue(ctx, gitsyncbaseenqueue.JobRequest{
		JobConfiguration: jobenqueue.JobConfiguration{OrgID: orgID},
		TicketID:         ticketID,
		ProjectID:        projectID,
	})
	if err != nil {
		return "", err
	}
	if len(stored) == 0 {
		return "", fmt.Errorf("no job returned")
	}
	return stored[0].ID, nil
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
		if num > 0 {
			opened = append(opened, PublishedPR{
				RepoKey:        route.RepoKey,
				Number:         num,
				URL:            url,
				InstallationID: route.InstallationID,
				OutcomeID:      o.ID,
			})
		}
		if err != nil {
			return opened, fmt.Errorf("open PR for %s: %w", route.RepoKey, err)
		}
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
	owner, name, err := execbranch.SplitFullName(route.RepoKey)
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
		return u.updatePRBody(ctx, provider, owner, name, route.RepoKey, *o.PRNumber, body)
	}

	res, err := ensurepr.Ensure(ctx, provider, ensurepr.Input{
		Owner:      owner,
		Repo:       name,
		HeadBranch: o.BranchName,
		BaseBranch: route.BaseBranch,
		Title:      title,
		Body:       body,
	})
	if err != nil {
		return 0, "", &output.ProviderError{Err: err}
	}
	if !res.Created {
		// ensurepr reuses without rewriting body; publish owns the final PR body.
		return u.updatePRBody(ctx, provider, owner, name, route.RepoKey, res.Number, body)
	}
	return res.Number, res.URL, nil
}

// updatePRBody returns the pull request it targeted even when the update fails.
func (u *UseCase) updatePRBody(
	ctx context.Context,
	provider output.VCSProvider,
	owner, name, repoKey string,
	num int,
	body string,
) (int, string, error) {
	url := fmt.Sprintf("https://github.com/%s/pull/%d", repoKey, num)
	if err := provider.UpdatePR(ctx, owner, name, num, vcs.UpdatePRInput{
		Body: &body,
	}); err != nil {
		return num, url, &output.ProviderError{Err: fmt.Errorf("update PR #%d: %w", num, err)}
	}
	return num, url, nil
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
	t, err := u.tickets.GetByID(ctx, att.TicketID)
	if err != nil {
		return nil, fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return nil, fmt.Errorf("ticket not found: %s", att.TicketID)
	}
	tracker, err := u.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return nil, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return nil, fmt.Errorf("tracker not found: %s", t.TicketTrackerID)
	}
	jobCfg := jobenqueue.JobConfiguration{OrgID: tracker.OrganizationID}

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
			JobConfiguration: jobCfg,
			InstallationID:   route.InstallationID,
			RepoFullName:     pr.RepoKey,
			PRNumber:         pr.Number,
			TicketID:         att.TicketID,
			AttemptID:        att.ID,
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
