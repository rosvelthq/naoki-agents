package environmentlifecycle

import (
	"context"
	"errors"
	"fmt"
	"time"

	"naokiagents/service/core/application/interfaces"
	envshared "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/application/library/jobenqueue"
	environmentbootenqueue "naokiagents/service/core/application/library/jobenqueue/environmentboot"
	domainenvironment "naokiagents/service/core/domain/environment"
)

const defaultEnvironmentTTL = 24 * time.Hour

// AgenticIdleTTL is how long a preview-class environment stays after evaluation
// finishes while awaiting TICKETS_EXECUTION reuse (or idle teardown).
const AgenticIdleTTL = 5 * time.Minute

// Provision inserts a BOOTING environment row and enqueues its boot job. Exactly one
// environment may be active per ticket; the boot worker re-resolves workspaces, so the
// request's repository/branch/digest are stored as an informational snapshot only.
func (s *EnvironmentLifecycleService) Provision(ctx context.Context, req interfaces.EnvironmentProvisionRequest) (*domainenvironment.Environment, error) {
	if s.dispatch == nil {
		return nil, errors.New("provision_environment: job dispatch not configured")
	}
	row, err := s.ProvisionBooting(ctx, req)
	if err != nil {
		return nil, err
	}

	if _, err := s.dispatch.Enqueue(ctx, environmentbootenqueue.JobRequest{
		JobConfiguration: jobenqueue.JobConfiguration{OrgID: req.OrganizationID},
		EnvironmentID:    row.ID,
		ProjectID:        req.ProjectID,
		TicketID:         req.TicketID,
	}); err != nil {
		row.Status = domainenvironment.StatusError
		row.LastError = fmt.Sprintf("enqueue boot job: %v", err)
		_ = s.environments.Update(ctx, *row)
		envshared.PublishEnvironmentChanged(ctx, s.broadcast, row.TicketID, row.ID, string(row.Status), row.LastError)
		return nil, fmt.Errorf("enqueue environment boot: %w", err)
	}

	// BOOTING was already published by ProvisionBooting.
	return row, nil
}

// ProvisionBooting inserts a BOOTING row only. Used when the caller boots inline
// (agentic evaluation) so ENVIRONMENT_BOOT is not blocked on the same project lock_key.
func (s *EnvironmentLifecycleService) ProvisionBooting(ctx context.Context, req interfaces.EnvironmentProvisionRequest) (*domainenvironment.Environment, error) {
	if req.TicketID == "" {
		return nil, errors.New("provision_environment: ticket_id is required")
	}

	active, err := s.environments.GetActiveByTicketID(ctx, req.TicketID)
	if err != nil {
		return nil, fmt.Errorf("check active environment: %w", err)
	}
	if active != nil {
		return nil, fmt.Errorf("environment already active for ticket %s", req.TicketID)
	}

	ttl := req.TTL
	if ttl <= 0 {
		ttl = defaultEnvironmentTTL
	}
	expires := time.Now().Add(ttl)
	row, err := s.environments.Insert(ctx, domainenvironment.Environment{
		ProjectID:    req.ProjectID,
		TicketID:     req.TicketID,
		RepositoryID: req.RepositoryID,
		Branch:       req.Branch,
		ImageDigest:  req.ImageDigest,
		Status:       domainenvironment.StatusBooting,
		CreatedBy:    req.CreatedBy,
		ExpiresAt:    &expires,
	})
	if err != nil {
		return nil, fmt.Errorf("insert environment: %w", err)
	}
	envshared.PublishEnvironmentChanged(ctx, s.broadcast, row.TicketID, row.ID, string(row.Status), "")
	return row, nil
}
