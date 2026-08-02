package reboot

import (
	"context"
	"fmt"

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
	if u.envProvider == nil {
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
	rows, err := u.envProvider.List(ctx, map[string]string{"naoki.environment_id": environmentID})
	if err != nil {
		return fmt.Errorf("list containers: %w", err)
	}
	if len(rows) == 0 {
		return fmt.Errorf("container not found for environment %s", environmentID)
	}
	for _, row := range rows {
		pull, err := u.envProvider.ExecContainer(ctx, row.ID,
			[]string{"/bin/sh", "-c", `git -C "${NAOKI_WORKDIR:-/workspace}" pull`},
			"/",
		)
		if err != nil {
			return fmt.Errorf("git pull %s: %w", row.ID, err)
		}
		if pull.ExitCode != 0 {
			return fmt.Errorf("git pull %s exit %d: %s", row.ID, pull.ExitCode, pull.Stderr)
		}
		touch, err := u.envProvider.ExecContainer(ctx, row.ID,
			[]string{"/bin/sh", "-c", "touch /tmp/naoki-run.restart"},
			"/",
		)
		if err != nil {
			return fmt.Errorf("touch restart %s: %w", row.ID, err)
		}
		if touch.ExitCode != 0 {
			return fmt.Errorf("touch restart %s exit %d", row.ID, touch.ExitCode)
		}
	}
	return nil
}
