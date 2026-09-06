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
//
// Teardown blocks until the provider confirms removal, which takes over a minute on
// cloud providers. Inbound callers bound to a request deadline MUST use
// RequestTeardown, which only enqueues the job so the work survives a disconnect.
type EnvironmentLifecycleService interface {
	Provision(ctx context.Context, req EnvironmentProvisionRequest) (*environment.Environment, error)
	// ProvisionBooting inserts a BOOTING row without enqueueing ENVIRONMENT_BOOT.
	// Callers that already hold the project job lock (e.g. TICKETS_EVALUATION) must
	// boot synchronously via boot.UseCase to avoid lock-key deadlock with the boot worker.
	ProvisionBooting(ctx context.Context, req EnvironmentProvisionRequest) (*environment.Environment, error)
	RequestTeardown(ctx context.Context, req EnvironmentTeardownRequest) (EnvironmentTeardownResult, error)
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

// EnvironmentTeardownRequest asks for an asynchronous teardown. Reboot re-provisions
// the environment from its own blueprint once the teardown completes.
type EnvironmentTeardownRequest struct {
	EnvironmentID string
	Reboot        bool
	CreatedBy     string
}

// EnvironmentTeardownResult reports the state of a teardown. For RequestTeardown it is
// the state the environment moved to on acceptance, not a terminal state.
type EnvironmentTeardownResult struct {
	EnvironmentID string
	Status        string
}
