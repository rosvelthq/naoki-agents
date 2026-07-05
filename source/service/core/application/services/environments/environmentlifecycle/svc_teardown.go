package environmentlifecycle

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	envshared "naokiagents/service/core/application/library/environments"
	domainenvironment "naokiagents/service/core/domain/environment"
)

// Teardown removes an environment's containers, drops its endpoints, and marks the
// row STOPPED. Unknown environments report STOPPED without error (idempotent).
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
	var removeErr error
	for _, row := range rows {
		if err := s.envProvider.Remove(ctx, row.ID); err != nil {
			removeErr = errors.Join(removeErr, err)
		}
	}
	if removeErr != nil {
		return interfaces.EnvironmentTeardownResult{}, fmt.Errorf("remove containers: %w", removeErr)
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
