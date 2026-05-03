// Package postgresql is the Postgres adapter for the
// [output.TicketExecutionRepository] port. The attempt table is mostly
// append-only — Create writes the initial RUNNING row and Update flips
// it to a terminal status. Per-repo outputs live in the child
// `ticket_execution_workspaces` table, written via InsertWorkspaceOutcome.
package postgresql

import (
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.TicketExecutionRepository = (*Repository)(nil)

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

const cols = `id, ticket_id, job_id, status, iteration_count, tokens_used, cost_usd, stopped_reason, started_at, completed_at`
