// Package postgresql is the [output.ImageRepository] adapter backed by
// the med_images table. Every query filters on organization_id from the
// bound [input.CurrentOrganization]; the object_path column is generated
// by the database from (organization_id, owner_kind, id), so the adapter
// never composes it by hand.
package postgresql

import (
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.ImageRepository = (*Repository)(nil)

type Repository struct {
	pg  *postgresql.Client
	org input.CurrentOrganization
}

func NewRepository(pg *postgresql.Client, org input.CurrentOrganization) *Repository {
	return &Repository{pg: pg, org: org}
}
