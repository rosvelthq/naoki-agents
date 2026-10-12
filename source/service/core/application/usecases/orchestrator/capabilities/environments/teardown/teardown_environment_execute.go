package teardown

import (
	"context"
	"errors"
	"fmt"
	"time"

	"naokiagents/service/core/application/interfaces"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/output"
)

const ticketEnvironmentsLimit = 10

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	targets, err := u.targets(ctx, cmd)
	if err != nil {
		return Response{}, err
	}
	if len(targets) == 0 {
		return Response{Status: string(domainenvironment.StatusStopped)}, nil
	}
	if cmd.Reboot && len(targets) > 1 {
		return Response{}, fmt.Errorf("teardown_environment: reboot targets exactly one environment, got %d", len(targets))
	}

	out := Response{Status: string(domainenvironment.StatusStopped)}
	for _, target := range targets {
		if _, err := u.lifecycle.Teardown(ctx, target.ID); err != nil {
			return Response{}, err
		}
		out.EnvironmentIDs = append(out.EnvironmentIDs, target.ID)
	}
	if !cmd.Reboot {
		return out, nil
	}

	replacement, err := u.reprovision(ctx, targets[0], cmd.CreatedBy)
	if err != nil {
		return Response{}, err
	}
	out.ReplacementID = replacement.ID
	out.Status = string(replacement.Status)
	return out, nil
}

// targets resolves the environments the job must tear down. An environment-scoped job
// addresses one row; the ticket-scoped form (ticket move) sweeps whatever is still
// active for the ticket.
func (u *UseCase) targets(ctx context.Context, cmd Command) ([]domainenvironment.Environment, error) {
	if cmd.EnvironmentID != "" {
		row, err := u.environments.GetByID(ctx, cmd.EnvironmentID)
		if err != nil {
			return nil, fmt.Errorf("get environment: %w", err)
		}
		if row == nil {
			return nil, nil
		}
		return []domainenvironment.Environment{*row}, nil
	}
	if cmd.TicketID == "" {
		return nil, errors.New("teardown_environment: environment_id or ticket_id is required")
	}
	rows, _, err := u.environments.List(ctx, output.EnvironmentListFilter{
		TicketID: cmd.TicketID,
		Limit:    ticketEnvironmentsLimit,
	})
	if err != nil {
		return nil, fmt.Errorf("list environments: %w", err)
	}
	active := make([]domainenvironment.Environment, 0, len(rows))
	for _, row := range rows {
		if row.Status.IsActive() {
			active = append(active, row)
		}
	}
	return active, nil
}

// reprovision rebuilds the environment from the torn down row. The boot job re-resolves
// workspaces (image, branch, naokifile), so the stored blueprint is a snapshot only.
func (u *UseCase) reprovision(
	ctx context.Context,
	previous domainenvironment.Environment,
	createdBy string,
) (*domainenvironment.Environment, error) {
	if createdBy == "" {
		createdBy = previous.CreatedBy
	}
	ttl, err := u.previewTTL(ctx, previous.OrganizationID)
	if err != nil {
		return nil, err
	}
	created, err := u.lifecycle.Provision(ctx, interfaces.EnvironmentProvisionRequest{
		OrganizationID: previous.OrganizationID,
		ProjectID:      previous.ProjectID,
		TicketID:       previous.TicketID,
		RepositoryID:   previous.RepositoryID,
		Branch:         previous.Branch,
		ImageDigest:    previous.ImageDigest,
		CreatedBy:      createdBy,
		TTL:            ttl,
	})
	if err != nil {
		return nil, err
	}
	if created == nil {
		return nil, errors.New("teardown_environment: provision returned no environment")
	}
	return created, nil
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
