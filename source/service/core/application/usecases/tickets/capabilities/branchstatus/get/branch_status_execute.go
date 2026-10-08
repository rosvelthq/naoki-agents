package get

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"naokiagents/service/core/application/library/ensurepr"
	"naokiagents/service/core/application/library/execbranch"
	execpayload "naokiagents/service/core/application/library/ticketeventappend/executed"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/domain/vcs"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if strings.TrimSpace(cmd.TicketID) == "" {
		return Response{}, fmt.Errorf("ticketID is required")
	}
	t, err := u.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return Response{}, fmt.Errorf("%w: %s", ticket.ErrNotFound, cmd.TicketID)
	}

	refs, err := u.ticketPullRequests(ctx, t)
	if err != nil {
		return Response{}, err
	}
	response := Response{TicketID: cmd.TicketID, Repos: []RepositoryStatus{}}
	for _, ref := range refs {
		status, ok := u.repositoryStatus(ctx, ref)
		if ok {
			response.Repos = append(response.Repos, status)
		}
	}
	if len(response.Repos) == 0 && len(refs) != 0 {
		// The recorded PRs are all merged or closed; a session reworking the
		// ticket opens a new one on the same branch, found only live.
		discovered, err := u.discoverOpenPRsByBranch(ctx, t)
		if err != nil {
			return Response{}, err
		}
		for _, ref := range discovered {
			if status, ok := u.repositoryStatus(ctx, ref); ok {
				response.Repos = append(response.Repos, status)
			}
		}
	}
	return response, nil
}

func (u *UseCase) repositoryStatus(ctx context.Context, ref execpayload.PullRequestRef) (RepositoryStatus, bool) {
	owner, repo, err := splitFullName(ref.RepoKey)
	if err != nil {
		slog.Warn("ticket branch status skipped repository", "repo", ref.RepoKey, "err", err)
		return RepositoryStatus{}, false
	}
	provider, err := u.vcs.ForInstallation(ctx, ref.InstallationID)
	if err != nil {
		slog.Warn("ticket branch status skipped repository", "repo", ref.RepoKey, "pr", ref.Number, "err", err)
		return RepositoryStatus{}, false
	}
	live, err := provider.GetPR(ctx, owner, repo, ref.Number)
	if err != nil || live == nil {
		slog.Warn("ticket branch status skipped repository", "repo", ref.RepoKey, "pr", ref.Number, "err", err)
		return RepositoryStatus{}, false
	}
	if live.State != vcs.PRStateOpen || strings.TrimSpace(live.BaseBranch) == "" || strings.TrimSpace(live.HeadBranch) == "" {
		return RepositoryStatus{}, false
	}
	ahead, behind, err := provider.CompareBranches(ctx, owner, repo, live.BaseBranch, live.HeadBranch)
	if err != nil {
		slog.Warn("ticket branch status skipped repository", "repo", ref.RepoKey, "pr", ref.Number, "err", err)
		return RepositoryStatus{}, false
	}
	return RepositoryStatus{
		RepoKey:           ref.RepoKey,
		BaseBranch:        live.BaseBranch,
		HeadBranch:        live.HeadBranch,
		Behind:            behind,
		Ahead:             ahead,
		Conflict:          live.MergeableState == vcs.PRMergeableStateDirty,
		PullRequestNumber: live.Number,
	}, true
}

// ticketPullRequests follows the same event-first and live-discovery fallback
// used by publish. Interactive session PRs do not have an EXECUTED event.
func (u *UseCase) ticketPullRequests(ctx context.Context, t *ticket.Ticket) ([]execpayload.PullRequestRef, error) {
	const pageSize = 100
	seen := map[string]bool{}
	var refs []execpayload.PullRequestRef
	for offset := 0; ; offset += pageSize {
		events, total, err := u.events.ListByTicket(ctx, t.ID, offset, pageSize)
		if err != nil {
			return nil, fmt.Errorf("list ticket events: %w", err)
		}
		for _, event := range events {
			if event.Kind != ticketevent.KindExecuted {
				continue
			}
			payload, err := execpayload.DecodePayload(event.Payload)
			if err != nil {
				return nil, fmt.Errorf("decode executed payload (event %s): %w", event.ID, err)
			}
			for _, ref := range payload.PullRequests {
				key := fmt.Sprintf("%s#%d", ref.RepoKey, ref.Number)
				if ref.RepoKey == "" || ref.Number == 0 || seen[key] {
					continue
				}
				seen[key] = true
				refs = append(refs, ref)
			}
		}
		if len(events) == 0 || offset+len(events) >= total {
			break
		}
	}
	if len(refs) != 0 {
		return refs, nil
	}
	return u.discoverOpenPRsByBranch(ctx, t)
}

func (u *UseCase) discoverOpenPRsByBranch(ctx context.Context, t *ticket.Ticket) ([]execpayload.PullRequestRef, error) {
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
	branch := execbranch.Name(t.ID)
	var refs []execpayload.PullRequestRef
	for _, row := range rows {
		owner, repo, err := splitFullName(row.Repository.FullName)
		if err != nil {
			continue
		}
		installationID := row.Repository.InstallationRID
		if installationID == "" {
			installation, getErr := u.installations.GetByID(ctx, row.Repository.InstallationID)
			if getErr != nil || installation == nil {
				continue
			}
			installationID = installation.InstallationRID
		}
		provider, err := u.vcs.ForInstallation(ctx, installationID)
		if err != nil {
			slog.Warn("ticket branch status discovery skipped repository", "repo", row.Repository.FullName, "err", err)
			continue
		}
		pr, err := ensurepr.FindOpen(ctx, provider, owner, repo, branch)
		if err != nil || pr == nil {
			if err != nil {
				slog.Warn("ticket branch status discovery skipped repository", "repo", row.Repository.FullName, "err", err)
			}
			continue
		}
		refs = append(refs, execpayload.PullRequestRef{
			RepoKey: row.Repository.FullName, Number: pr.Number, URL: pr.HTMLURL, InstallationID: installationID,
		})
	}
	return refs, nil
}

func splitFullName(full string) (owner, repo string, err error) {
	full = strings.TrimSpace(full)
	i := strings.IndexByte(full, '/')
	if i <= 0 || i >= len(full)-1 {
		return "", "", fmt.Errorf("invalid repo full name %q (want owner/name)", full)
	}
	return full[:i], full[i+1:], nil
}
