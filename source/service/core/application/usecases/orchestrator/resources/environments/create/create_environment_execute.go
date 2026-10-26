package create

import (
	"context"
	"errors"
	"fmt"
	"time"

	"naokiagents/service/core/application/interfaces"
	envshared "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/domain/variable"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.TicketID == "" {
		return Response{}, errors.New("create_environment: ticket_id is required")
	}

	projectID, orgID, err := u.resolveProjectScope(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, err
	}
	ready, err := u.requestSupabaseBranches(ctx, orgID, projectID, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("request Supabase preview branches: %w", err)
	}
	if !ready {
		return Response{TicketID: cmd.TicketID, ProjectID: projectID, Status: "PREPARING"}, nil
	}
	ws, _, _, err := u.resolveWorkspaces(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, err
	}
	var missing []interfaces.ExecWorkspace
	for i := range ws {
		ref, found, err := u.images.Resolve(ctx, *ws[i].Build)
		if err != nil {
			return Response{}, fmt.Errorf("%s: %w", ws[i].ShortName, err)
		}
		if !found {
			missing = append(missing, ws[i])
			continue
		}
		build := *ws[i].Build
		build.Digest = envshared.ImageDigest(ref)
		ws[i].Build = &build
	}
	if len(missing) > 0 {
		for _, workspace := range missing {
			if err := u.images.RequestRebuild(ctx, orgID, workspace.Repo.ID); err != nil {
				return Response{}, err
			}
		}
		return Response{TicketID: cmd.TicketID, ProjectID: projectID, Status: "PREPARING"}, nil
	}
	entry := envshared.EntryWorkspace(ws)
	ttl, err := u.previewTTL(ctx, orgID)
	if err != nil {
		return Response{}, err
	}

	row, err := u.lifecycle.Provision(ctx, interfaces.EnvironmentProvisionRequest{
		OrganizationID: orgID,
		ProjectID:      projectID,
		TicketID:       cmd.TicketID,
		RepositoryID:   entry.Repo.ID,
		Branch:         entry.Branch,
		ImageDigest:    entry.Build.Digest,
		CreatedBy:      cmd.CreatedBy,
		TTL:            ttl,
	})
	if err != nil {
		return Response{}, err
	}

	return Response{
		ID:        row.ID,
		TicketID:  row.TicketID,
		ProjectID: row.ProjectID,
		Status:    string(row.Status),
		AppStatus: string(row.AppStatus),
		AppError:  row.AppError,
		ExpiresAt: row.ExpiresAt,
		CreatedAt: row.CreatedAt,
	}, nil
}

func (u *UseCase) previewTTL(ctx context.Context, organizationID string) (time.Duration, error) {
	if u.runtimeSettings == nil {
		return u.cfg.TTL, nil
	}
	settings, err := u.runtimeSettings.Get(ctx, organizationID)
	if err != nil {
		return 0, fmt.Errorf("get organization runtime settings: %w", err)
	}
	return settings.PreviewTTL(u.cfg.TTL), nil
}

func (u *UseCase) resolveProjectScope(ctx context.Context, ticketID string) (string, string, error) {
	tk, err := u.tickets.GetByID(ctx, ticketID)
	if err != nil {
		return "", "", fmt.Errorf("get ticket: %w", err)
	}
	if tk == nil {
		return "", "", fmt.Errorf("ticket not found: %s", ticketID)
	}
	tracker, err := u.trackers.GetByID(ctx, tk.TicketTrackerID)
	if err != nil {
		return "", "", fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return "", "", fmt.Errorf("tracker not found: %s", tk.TicketTrackerID)
	}
	return tracker.ProjectID, tracker.OrganizationID, nil
}

// resolveWorkspaces mirrors boot.UseCase.resolveWorkspaces — keep both in sync.
func (u *UseCase) resolveWorkspaces(ctx context.Context, ticketID string) ([]interfaces.ExecWorkspace, string, string, error) {
	tk, err := u.tickets.GetByID(ctx, ticketID)
	if err != nil {
		return nil, "", "", fmt.Errorf("get ticket: %w", err)
	}
	if tk == nil {
		return nil, "", "", fmt.Errorf("ticket not found: %s", ticketID)
	}
	tracker, err := u.trackers.GetByID(ctx, tk.TicketTrackerID)
	if err != nil {
		return nil, "", "", fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return nil, "", "", fmt.Errorf("tracker not found: %s", tk.TicketTrackerID)
	}

	links, err := u.links.ListByProjectWithRepo(ctx, tracker.ProjectID)
	if err != nil {
		return nil, "", "", fmt.Errorf("list repo links: %w", err)
	}
	if len(links) == 0 {
		return nil, "", "", errors.New("project has no linked repositories")
	}

	valueTarget := variable.ValueTarget(tk.ActiveValueTarget)
	if valueTarget == "" {
		valueTarget = variable.ValueTargetDevelopment
	}

	workspaces := make([]interfaces.ExecWorkspace, 0, len(links))
	for _, row := range links {
		ws, gate, err := u.workspaces.Resolve(ctx, interfaces.ResolveExecWorkspaceInput{
			ProjectID: tracker.ProjectID, Link: row.Link, Repo: row.Repository,
			TicketID: ticketID, ValueTarget: valueTarget,
		})
		if err != nil {
			return nil, "", "", err
		}
		if gate != nil {
			return nil, "", "", errors.New(gate.Note)
		}
		workspaces = append(workspaces, ws)
	}
	return workspaces, tracker.ProjectID, tracker.OrganizationID, nil
}
