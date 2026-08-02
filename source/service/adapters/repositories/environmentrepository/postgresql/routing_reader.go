package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.EnvironmentRoutingReader = (*RoutingReader)(nil)

// RoutingReader performs unscoped reads for the environment subdomain proxy.
type RoutingReader struct {
	pg *postgresql.Client
}

func NewRoutingReader(pg *postgresql.Client) *RoutingReader {
	return &RoutingReader{pg: pg}
}

func (r *RoutingReader) GetByID(ctx context.Context, id string) (*environment.Environment, error) {
	row := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT `+environmentColumns+` FROM orc_environments WHERE id = $1`, id,
	)
	p, err := scanEnvironment(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &p, nil
}

func (r *RoutingReader) GetEndpointByID(ctx context.Context, endpointID string) (*environment.Endpoint, error) {
	row := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT `+endpointColumns+` FROM orc_environment_endpoints WHERE id = $1`,
		endpointID,
	)
	ep, err := scanEndpoint(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &ep, nil
}

func (r *RoutingReader) ListEndpoints(ctx context.Context, environmentID string) ([]environment.Endpoint, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT `+endpointColumns+` FROM orc_environment_endpoints WHERE environment_id = $1 ORDER BY created_at ASC, container_name, id`,
		environmentID,
	)
	if err != nil {
		return nil, fmt.Errorf("list endpoints: %w", err)
	}
	defer rows.Close()
	var out []environment.Endpoint
	for rows.Next() {
		ep, err := scanEndpoint(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ep)
	}
	return out, rows.Err()
}
