package postgresql

import (
	"errors"

	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.BillingSubscriptionRepository = (*Repository)(nil)

var errOrganizationIDRequired = errors.New("organization_id is required")

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}
