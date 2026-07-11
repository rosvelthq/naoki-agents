package postgresql

import (
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.SessionStateRepository = (*Repository)(nil)

type Repository struct {
	pg  *postgresql.Client
	org input.CurrentOrganization
}

func NewRepository(pg *postgresql.Client, org input.CurrentOrganization) *Repository {
	if pg == nil || pg.DB == nil {
		panic("sessionstaterepository: postgres client is required")
	}
	return &Repository{pg: pg, org: org}
}
