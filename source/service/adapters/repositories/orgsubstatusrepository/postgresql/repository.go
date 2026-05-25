// Package postgresql is the Postgres adapter for the
// [output.OrgSubStatusRepository] port. The "builtin" sublabel
// (label == status string) is implicit and never stored.
package postgresql

import (
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.OrgSubStatusRepository = (*Repository)(nil)

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}
