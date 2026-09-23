package reboot

import (
	"context"
	"fmt"
	"naokiagents/services/ecosystem"
	"strings"

	"naokiagents/service/core/application/interfaces"
	envshared "naokiagents/service/core/application/library/environments"
	domainenvironment "naokiagents/service/core/domain/environment"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.EnvironmentID == "" {
		return Response{}, fmt.Errorf("reboot_environment: id is required")
	}
	mode := cmd.Mode
	if mode == "" {
		mode = ModeSoft
	}

	p, err := u.environments.GetByID(ctx, cmd.EnvironmentID)
	if err != nil {
		return Response{}, fmt.Errorf("get environment: %w", err)
	}
	if p == nil {
		return Response{}, fmt.Errorf("environment not found: %s", cmd.EnvironmentID)
	}

	switch mode {
	case ModeHard:
		return u.hardReboot(ctx, p, cmd.CreatedBy)
	case ModeSoft:
		return u.softRebootAndReport(ctx, p)
	default:
		return Response{}, fmt.Errorf("invalid reboot mode %q", mode)
	}
}

// hardReboot hands the tear down and re-provision to the teardown worker and reports
// the environment as REBOOTING. Both halves together run for minutes — well past any
// inbound request deadline — so the caller is answered on acceptance, not completion.
func (u *UseCase) hardReboot(ctx context.Context, p *domainenvironment.Environment, createdBy string) (Response, error) {
	res, err := u.lifecycle.RequestTeardown(ctx, interfaces.EnvironmentTeardownRequest{
		EnvironmentID: p.ID,
		Reboot:        true,
		CreatedBy:     createdBy,
	})
	if err != nil {
		return Response{}, err
	}
	return Response{ID: res.EnvironmentID, Status: res.Status, UpdatedAt: p.UpdatedAt}, nil
}

func (u *UseCase) softRebootAndReport(ctx context.Context, p *domainenvironment.Environment) (Response, error) {
	if u.ecosystems == nil {
		return Response{}, fmt.Errorf("environments provider not configured")
	}
	p.Status = domainenvironment.StatusRebooting
	if err := u.environments.Update(ctx, *p); err != nil {
		return Response{}, err
	}
	envshared.PublishEnvironmentChanged(ctx, u.broadcast, p.TicketID, p.ID, string(p.Status), "")
	if err := u.softReboot(ctx, p.ID); err != nil {
		p.Status = domainenvironment.StatusError
		p.LastError = err.Error()
		_ = u.environments.Update(ctx, *p)
		envshared.PublishEnvironmentChanged(ctx, u.broadcast, p.TicketID, p.ID, string(p.Status), p.LastError)
		return Response{}, err
	}
	p.Status = domainenvironment.StatusRunning
	p.LastError = ""
	if err := u.environments.Update(ctx, *p); err != nil {
		return Response{}, err
	}
	envshared.PublishEnvironmentChanged(ctx, u.broadcast, p.TicketID, p.ID, string(p.Status), "")

	updated, err := u.environments.GetByID(ctx, p.ID)
	if err != nil {
		return Response{}, fmt.Errorf("get environment: %w", err)
	}
	if updated == nil {
		return Response{}, fmt.Errorf("environment not found: %s", p.ID)
	}
	endpoints, err := u.environments.ListEndpointsByEnvironmentID(ctx, updated.ID)
	if err != nil {
		return Response{}, fmt.Errorf("list endpoints: %w", err)
	}
	return Response{
		ID: updated.ID, Status: string(updated.Status),
		URL:       envshared.EntryURL(updated.ID, endpoints, u.cfg.EnvironmentDomain, u.cfg.PublicBaseURL),
		Endpoints: envshared.BuildEndpointViews(updated.ID, endpoints, u.cfg.EnvironmentDomain, u.cfg.PublicBaseURL),
		UpdatedAt: updated.UpdatedAt,
	}, nil
}

func (u *UseCase) softReboot(ctx context.Context, environmentID string) error {
	// The units come from the environment's own endpoints. Asking the driver to
	// discover them by label needed a capability the remote protocol does not have,
	// and the answer was already stored.
	refs, err := u.storedUnitRefs(ctx, environmentID)
	if err != nil {
		return err
	}
	if len(refs) == 0 {
		return fmt.Errorf("container not found for environment %s", environmentID)
	}
	for _, ref := range refs {
		pull, err := u.ecosystems.Exec(ctx, ref, ecosystem.Command{
			Argv:    []string{"/bin/sh", "-c", `git -C "${NAOKI_WORKDIR:-/workspace}" pull`},
			WorkDir: "/",
		})
		if err != nil {
			return fmt.Errorf("git pull %s: %w", ref, err)
		}
		if pull.ExitCode != 0 {
			return fmt.Errorf("git pull %s exit %d: %s", ref, pull.ExitCode, pull.Stderr)
		}
		touch, err := u.ecosystems.Exec(ctx, ref, ecosystem.Command{
			Argv:    []string{"/bin/sh", "-c", "touch /tmp/naoki-run.restart"},
			WorkDir: "/",
		})
		if err != nil {
			return fmt.Errorf("touch restart %s: %w", ref, err)
		}
		if touch.ExitCode != 0 {
			return fmt.Errorf("touch restart %s exit %d", ref, touch.ExitCode)
		}
	}
	return nil
}

// storedUnitRefs is every distinct unit of the environment, from its endpoints. One
// container publishing three ports is three rows, so they are deduplicated: pulling
// three times in the same workspace would work and waste two round trips.
func (u *UseCase) storedUnitRefs(ctx context.Context, environmentID string) ([]ecosystem.UnitRef, error) {
	eps, err := u.environments.ListEndpointsByEnvironmentID(ctx, environmentID)
	if err != nil {
		return nil, fmt.Errorf("list endpoints: %w", err)
	}
	seen := map[string]struct{}{}
	out := make([]ecosystem.UnitRef, 0, len(eps))
	for _, ep := range eps {
		ref := strings.TrimSpace(ep.ContainerRef)
		if ref == "" {
			continue
		}
		if _, dup := seen[ref]; dup {
			continue
		}
		seen[ref] = struct{}{}
		out = append(out, ecosystem.UnitRef(ref))
	}
	return out, nil
}
