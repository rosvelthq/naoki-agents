package output

import (
	"context"

	"naokiagents/service/core/domain/environment"
)

// EnvironmentRoutingReader loads environment rows by global id for the public
// environment host edge, before organization scope is established. Callers
// must enforce project RBAC after resolving organization_id.
type EnvironmentRoutingReader interface {
	GetByID(ctx context.Context, id string) (*environment.Environment, error)
	ListEndpoints(ctx context.Context, environmentID string) ([]environment.Endpoint, error)
}
