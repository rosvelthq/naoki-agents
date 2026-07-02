// Package postgresql is the [output.EntityImageRepository] adapter. It
// updates the per-entity image pointer columns (org_members.avatar_image_id,
// org_organizations.logo_image_id, org_agents.image_id), each org-scoped
// via the bound [input.CurrentOrganization].
package postgresql

import (
	"database/sql"

	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.EntityImageRepository = (*Repository)(nil)

type Repository struct {
	pg  *postgresql.Client
	org input.CurrentOrganization
}

func NewRepository(pg *postgresql.Client, org input.CurrentOrganization) *Repository {
	return &Repository{pg: pg, org: org}
}

func toNull(s string) sql.NullString {
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}
