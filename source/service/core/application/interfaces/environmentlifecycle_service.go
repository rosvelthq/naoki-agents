package interfaces

import (
	"context"
	"time"

	"naokiagents/service/core/domain/environment"
)

// EnvironmentLifecycleService provisions and tears down ticket-scoped environments.
// Provision inserts a BOOTING row and enqueues the asynchronous boot job; the boot
// worker resolves workspaces and flips the row to RUNNING or ERROR. Teardown is
// idempotent: tearing down an unknown environment reports STOPPED without error.
type EnvironmentLifecycleService interface {
	Provision(ctx context.Context, req EnvironmentProvisionRequest) (*environment.Environment, error)
	Teardown(ctx context.Context, environmentID string) (EnvironmentTeardownResult, error)
}

// EnvironmentProvisionRequest is the blueprint for a new environment row. Repository,
// branch, and image digest are informational snapshots; the boot job re-resolves the
// project's workspaces at boot time.
type EnvironmentProvisionRequest struct {
	OrganizationID string
	ProjectID      string
	TicketID       string
	RepositoryID   string
	Branch         string
	ImageDigest    string
	CreatedBy      string
	TTL            time.Duration
}

// EnvironmentTeardownResult reports the terminal state of a teardown.
type EnvironmentTeardownResult struct {
	EnvironmentID string
	Status        string
}
