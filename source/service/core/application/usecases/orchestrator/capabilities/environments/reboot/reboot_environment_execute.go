package reboot

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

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

// RetryApp exposes the soft path to session tools without duplicating its state transitions.
func (u *UseCase) RetryApp(ctx context.Context, environmentID string) error {
	res, err := u.Execute(ctx, Command{EnvironmentID: environmentID, Mode: ModeSoft})
	if err != nil {
		return err
	}
	if res.AppStatus == string(domainenvironment.AppStatusError) {
		return errors.New(res.AppError)
	}
	return nil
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
	if p.Status != domainenvironment.StatusRunning {
		return Response{}, fmt.Errorf("environment %s is %s, expected RUNNING", p.ID, p.Status)
	}
	p.AppStatus = domainenvironment.AppStatusStarting
	p.AppError = ""
	if err := u.environments.Update(ctx, *p); err != nil {
		return Response{}, err
	}
	envshared.PublishEnvironmentAppChanged(ctx, u.broadcast, p.TicketID, p.ID, string(p.Status), p.AppStatus, "")
	// An app that still does not start is a result, not a failed request: the
	// caller gets the environment back with app_status=error and the reason.
	p.AppStatus = domainenvironment.AppStatusReady
	p.AppError = ""
	if err := u.appRetrier.RetryApp(ctx, p.ID); err != nil {
		p.AppStatus = domainenvironment.AppStatusError
		p.AppError = limitAppError(err.Error())
	}
	if err := u.environments.Update(ctx, *p); err != nil {
		return Response{}, fmt.Errorf("persist app retry (%s): %w", p.AppStatus, err)
	}
	envshared.ClearBootPhase(ctx, u.environments, p.ID)
	envshared.PublishEnvironmentAppChanged(ctx, u.broadcast, p.TicketID, p.ID, string(p.Status), p.AppStatus, p.AppError)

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
		AppStatus: string(updated.AppStatus), AppError: updated.AppError,
		URL:       envshared.EntryURL(updated.ID, endpoints, u.cfg.EnvironmentDomain, u.cfg.PublicBaseURL),
		Endpoints: envshared.BuildEndpointViews(updated.ID, endpoints, u.cfg.EnvironmentDomain, u.cfg.PublicBaseURL),
		UpdatedAt: updated.UpdatedAt,
	}, nil
}

func limitAppError(message string) string {
	const maxBytes = 4096
	if len(message) <= maxBytes {
		return message
	}
	headEnd := 1024
	for headEnd > 0 && !utf8.RuneStart(message[headEnd]) {
		headEnd--
	}
	tailStart := len(message) - (maxBytes - 1029)
	for tailStart < len(message) && !utf8.RuneStart(message[tailStart]) {
		tailStart++
	}
	return message[:headEnd] + "\n…\n" + message[tailStart:]
}
