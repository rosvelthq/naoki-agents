package environmentlifecycle

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"naokiagents/service/core/application/interfaces"
	envshared "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/application/library/gitcloneurl"
	"naokiagents/service/core/application/library/gitpersist"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/output"
)

// Teardown removes an environment's containers, drops its endpoints, and marks the
// row STOPPED. Unknown environments report STOPPED without error (idempotent).
//
// Before removing containers it best-effort commits and force-pushes dirty or
// unpushed workspace changes so ephemeral environments do not drop work.
func (s *EnvironmentLifecycleService) Teardown(ctx context.Context, environmentID string) (interfaces.EnvironmentTeardownResult, error) {
	if environmentID == "" {
		return interfaces.EnvironmentTeardownResult{}, errors.New("teardown_environment: id is required")
	}
	p, err := s.environments.GetByID(ctx, environmentID)
	if err != nil {
		return interfaces.EnvironmentTeardownResult{}, fmt.Errorf("get environment: %w", err)
	}
	if p == nil {
		return interfaces.EnvironmentTeardownResult{
			EnvironmentID: environmentID,
			Status:        string(domainenvironment.StatusStopped),
		}, nil
	}

	rows, err := s.envProvider.List(ctx, map[string]string{"naoki.environment_id": p.ID})
	if err != nil {
		return interfaces.EnvironmentTeardownResult{}, fmt.Errorf("list containers: %w", err)
	}
	s.emergencyPersist(ctx, p, rows)
	var removeErr error
	for _, row := range rows {
		if err := s.envProvider.Remove(ctx, row.ID); err != nil {
			removeErr = errors.Join(removeErr, err)
		}
	}
	if removeErr != nil && !s.containersGone(ctx, p.ID) {
		return interfaces.EnvironmentTeardownResult{}, fmt.Errorf("remove containers: %w", removeErr)
	}
	if removeErr != nil {
		slog.Warn("environment teardown: remove reported an error but no containers remain",
			"environment_id", p.ID,
			"err", removeErr,
		)
	}

	p.Status = domainenvironment.StatusStopped
	_ = s.environments.DeleteEndpointsByEnvironmentID(ctx, p.ID)
	if err := s.environments.Update(ctx, *p); err != nil {
		return interfaces.EnvironmentTeardownResult{}, fmt.Errorf("mark stopped: %w", err)
	}
	envshared.PublishEnvironmentChanged(ctx, s.broadcast, p.TicketID, p.ID, string(p.Status), "")
	return interfaces.EnvironmentTeardownResult{
		EnvironmentID: p.ID,
		Status:        string(p.Status),
	}, nil
}

// containersGone re-checks the provider after a failed Remove. Removal is
// asynchronous, so an error can mean "not confirmed yet" rather than "still
// there"; leaving the row RUNNING when nothing remains strands the environment
// as a zombie the UI keeps offering.
func (s *EnvironmentLifecycleService) containersGone(ctx context.Context, environmentID string) bool {
	rows, err := s.envProvider.List(ctx, map[string]string{"naoki.environment_id": environmentID})
	return err == nil && len(rows) == 0
}

func (s *EnvironmentLifecycleService) emergencyPersist(ctx context.Context, p *domainenvironment.Environment, rows []output.ListedEnvironment) {
	var refresh func(context.Context) (string, error)
	if p != nil && s.repos != nil && s.vcs != nil && strings.TrimSpace(p.RepositoryID) != "" {
		repoID := p.RepositoryID
		refresh = func(ctx context.Context) (string, error) {
			return gitcloneurl.ForRepository(ctx, s.repos, s.vcs, repoID)
		}
	}
	envID := ""
	if p != nil {
		envID = p.ID
	}
	for _, row := range rows {
		res, err := gitpersist.PersistContainer(ctx, s.envProvider, row.ID, gitpersist.Options{
			Message:          gitpersist.DefaultEmergencyMessage,
			Force:            true,
			RefreshRemoteURL: refresh,
		})
		if err != nil {
			slog.Warn("environment teardown: emergency git persist failed",
				"environment_id", envID,
				"container_id", row.ID,
				"err", err,
				"push_stderr", res.PushStderr,
			)
			continue
		}
		if res.Committed || res.Pushed {
			slog.Info("environment teardown: emergency git persist ok",
				"environment_id", envID,
				"container_id", row.ID,
				"branch", res.Branch,
				"committed", res.Committed,
				"pushed", res.Pushed,
				"head", res.HeadSHA,
			)
		}
	}
}
