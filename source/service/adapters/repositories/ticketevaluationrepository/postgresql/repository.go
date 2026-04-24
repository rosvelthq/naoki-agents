// Package postgresql is the Postgres adapter for the
// [output.TicketEvaluationRepository] port. The table is append-only;
// there is no Update method on purpose.
package postgresql

import (
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.TicketEvaluationRepository = (*Repository)(nil)

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

const cols = `id, ticket_id, verdict, complexity, confidence, summary, reasoning, source, source_ref, created_at`
