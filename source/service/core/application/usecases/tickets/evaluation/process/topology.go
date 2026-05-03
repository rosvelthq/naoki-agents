package process

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// ResolvedRepo is the in-memory description of one repository involved in
// the job. It is built fresh from the domain at Execute time so the queue
// row stays minimal and a repo move between enqueue and execute does not
// run against stale topology.
type ResolvedRepo struct {
	// InstallationID is the provider-native external id the
	// VCSProviderRegistry expects (e.g. GitHub: numeric BIGINT as string).
	InstallationID string
	Owner, Name    string
	DefaultBranch  string
}

// Key returns the "owner/name" shorthand used in labels and logs.
func (r ResolvedRepo) Key() string { return r.Owner + "/" + r.Name }

// ResolvedTopology is everything the worker needs to spin up sandboxes
// for a ticket-scoped job.
type ResolvedTopology struct {
	OrganizationID string
	ProjectID      string
	Repos          []ResolvedRepo
}

// resolveTopology runs the chain ticket → tracker → project → links
// → external installation IDs. Lives here so the resolution happens at
// run time instead of enqueue time, and a repo move between enqueue
// and execute cannot run against stale topology.
func resolveTopology(
	ctx context.Context,
	t *ticket.Ticket,
	trackers output.TicketTrackerRepository,
	links output.VCSRepositoryLinkRepository,
	installations output.VCSInstallationRepository,
) (ResolvedTopology, error) {
	var res ResolvedTopology

	tracker, err := trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return res, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return res, fmt.Errorf("tracker not found: %s", t.TicketTrackerID)
	}
	res.OrganizationID = tracker.OrganizationID
	res.ProjectID = tracker.ProjectID

	repoLinks, err := links.ListByProjectWithRepo(ctx, res.ProjectID)
	if err != nil {
		return res, fmt.Errorf("list repo links: %w", err)
	}
	if len(repoLinks) == 0 {
		return res, errors.New("project has no linked repositories")
	}

	externalByInternal := make(map[string]string, 2)
	for _, row := range repoLinks {
		l, repo := row.Link, row.Repository
		owner, name, err := splitFullName(repo.FullName)
		if err != nil {
			return res, fmt.Errorf("link %s: %w", l.ID, err)
		}
		branch := l.DefaultBranch
		if branch == "" {
			branch = "main"
		}
		external, ok := externalByInternal[repo.InstallationID]
		if !ok {
			inst, err := installations.GetByID(ctx, repo.InstallationID)
			if err != nil {
				return res, fmt.Errorf("link %s: get installation %s: %w", l.ID, repo.InstallationID, err)
			}
			if inst == nil {
				return res, fmt.Errorf("link %s: installation %s not found", l.ID, repo.InstallationID)
			}
			external = inst.InstallationRID
			externalByInternal[repo.InstallationID] = external
		}
		res.Repos = append(res.Repos, ResolvedRepo{
			InstallationID: external,
			Owner:          owner,
			Name:           name,
			DefaultBranch:  branch,
		})
	}
	return res, nil
}

func splitFullName(full string) (owner, name string, err error) {
	parts := strings.SplitN(full, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("invalid full name %q (want owner/name)", full)
	}
	return parts[0], parts[1], nil
}
