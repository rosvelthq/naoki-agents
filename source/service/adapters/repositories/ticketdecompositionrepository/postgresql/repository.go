// Package postgresql is the Postgres adapter for the
// [output.TicketDecompositionRepository] port. The table is append-only;
// there is no Update method on purpose.
package postgresql

import (
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.TicketDecompositionRepository = (*Repository)(nil)

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

const cols = `id, parent_ticket_id, job_id, summary, reasoning, child_ticket_ids, source, source_ref, created_at`
