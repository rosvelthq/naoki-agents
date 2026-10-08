package output

import (
	"context"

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

// EnvironmentListFilter scopes list queries.
type EnvironmentListFilter struct {
	TicketID  string
	ProjectID string
	Offset    int
	Limit     int
}
