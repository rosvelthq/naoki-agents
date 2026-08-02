package environmentlifecycle

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	envshared "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/application/library/jobenqueue"
	environmentteardownenqueue "naokiagents/service/core/application/library/jobenqueue/environmentteardown"
	domainenvironment "naokiagents/service/core/domain/environment"
)

// RequestTeardown enqueues the teardown job and returns immediately.
//
// Removing cloud infrastructure takes over a minute: stopping the task, settling Cloud
// Map, and deleting the security group each have their own waits. Running that inside
// an inbound request means a load balancer idle timeout cancels the context mid-flight,
// the row is never marked STOPPED, and the environment survives in the UI pointing at
// infrastructure that is already gone. The job outlives the request and the connection.
func (s *EnvironmentLifecycleService) RequestTeardown(
	ctx context.Context,
	req interfaces.EnvironmentTeardownRequest,
) (interfaces.EnvironmentTeardownResult, error) {
	if req.EnvironmentID == "" {
		return interfaces.EnvironmentTeardownResult{}, errors.New("request_environment_teardown: id is required")
	}
	if s.dispatch == nil {
		return interfaces.EnvironmentTeardownResult{}, errors.New("request_environment_teardown: job dispatch not configured")
	}

	p, err := s.environments.GetByID(ctx, req.EnvironmentID)
	if err != nil {
		return interfaces.EnvironmentTeardownResult{}, fmt.Errorf("get environment: %w", err)
	}
	if p == nil {
		return interfaces.EnvironmentTeardownResult{
			EnvironmentID: req.EnvironmentID,
			Status:        string(domainenvironment.StatusStopped),
		}, nil
	}

	// A plain teardown of an already stopped environment has nothing to do, and moving
	// it back to STOPPING would make a terminal row look active again. A reboot is
	// different: it is a request to bring the environment back, so it proceeds.
	if !req.Reboot && p.Status == domainenvironment.StatusStopped {
		return interfaces.EnvironmentTeardownResult{
			EnvironmentID: p.ID,
			Status:        string(domainenvironment.StatusStopped),
		}, nil
	}

	target := domainenvironment.StatusStopping
	if req.Reboot {
		target = domainenvironment.StatusRebooting
	}

	// Re-requesting the same intent on a row already in the target status writes the
	// value it already has and broadcasts a change that did not happen. Skip both; the
	// enqueue below still runs, because a row can sit in STOPPING with a job that died
	// terminally and clicking destroy again is how that is recovered.
	previous := p.Status
	if p.Status != target {
		p.Status = target
		if err := s.environments.Update(ctx, *p); err != nil {
			return interfaces.EnvironmentTeardownResult{}, fmt.Errorf("mark %s: %w", p.Status, err)
		}
		envshared.PublishEnvironmentChanged(ctx, s.broadcast, p.TicketID, p.ID, string(p.Status), "")
	}

	if _, err := s.dispatch.Enqueue(ctx, environmentteardownenqueue.JobRequest{
		JobConfiguration: jobenqueue.JobConfiguration{OrgID: p.OrganizationID},
		TicketID:         p.TicketID,
		EnvironmentID:    p.ID,
		Reboot:           req.Reboot,
		CreatedBy:        req.CreatedBy,
	}); err != nil {
		if p.Status != previous {
			p.Status = previous
			_ = s.environments.Update(ctx, *p)
			envshared.PublishEnvironmentChanged(ctx, s.broadcast, p.TicketID, p.ID, string(p.Status), "")
		}
		return interfaces.EnvironmentTeardownResult{}, fmt.Errorf("enqueue environment teardown: %w", err)
	}

	return interfaces.EnvironmentTeardownResult{
		EnvironmentID: p.ID,
		Status:        string(p.Status),
	}, nil
}
