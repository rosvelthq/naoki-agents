package output

import (
	"context"
	"time"

	"naokiagents/service/core/domain/environment"
)

// EnvironmentRepository persists orc_environments rows and orc_environment_endpoints.
type EnvironmentRepository interface {
	Insert(ctx context.Context, p environment.Environment) (*environment.Environment, error)
	GetByID(ctx context.Context, id string) (*environment.Environment, error)
	GetActiveByTicketID(ctx context.Context, ticketID string) (*environment.Environment, error)
	List(ctx context.Context, filter EnvironmentListFilter) ([]environment.Environment, int, error)
	Update(ctx context.Context, p environment.Environment) error
	SetPhase(ctx context.Context, id string, phase environment.Phase) error

	ReplaceEndpoints(ctx context.Context, environmentID string, endpoints []environment.Endpoint) error
	ListEndpointsByEnvironmentID(ctx context.Context, environmentID string) ([]environment.Endpoint, error)
	GetEndpoint(ctx context.Context, environmentID, containerName string, port int) (*environment.Endpoint, error)
	DeleteEndpointsByEnvironmentID(ctx context.Context, environmentID string) error
}

// EnvironmentUsageRepository reads preview resource usage across organizations.
// Usage intervals themselves are written by EnvironmentRepository.Update: every
// status change goes through it, so RUNNING opens one and anything else closes it.
type EnvironmentUsageRepository interface {
	// PreviewUsage sums the reservations of the org's live environments (except
	// excludeEnvironmentID) and the vCPU-seconds run inside the period.
	PreviewUsage(ctx context.Context, organizationID, excludeEnvironmentID string, periodStart, periodEnd time.Time) (EnvironmentUsage, error)
	PreviewGrace(ctx context.Context, organizationID string) (*time.Time, error)
	SetPreviewGrace(ctx context.Context, organizationID string, overSince time.Time) error
	ClearPreviewGrace(ctx context.Context, organizationID string) error
	ListRunningEnvironments(ctx context.Context, organizationID string) ([]RunningEnvironment, error)
	// ListOrganizationsWithRunningEnvironments also closes intervals left open
	// by an environment that is no longer RUNNING (a missed status write).
	ListOrganizationsWithRunningEnvironments(ctx context.Context) ([]string, error)
}

type EnvironmentUsage struct {
	ConcurrentCPUMillis int64
	ConcurrentMemoryMiB int64
	VCPUSeconds         float64
}

type RunningEnvironment struct {
	ID       string
	TicketID string
}

// EnvironmentListFilter scopes list queries.
type EnvironmentListFilter struct {
	TicketID  string
	ProjectID string
	Offset    int
	Limit     int
}
