package wire

import (
	"context"
	"fmt"
	"os"
	"strings"

	jobmachinebridge "naokiagents/service/adapters/jobqueue/jobmachine"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
	jobmachinememory "naokiagents/services/jobmachine/memory"
	jobmachinepg "naokiagents/services/jobmachine/postgres"
)

// buildJobQueue selects the JobQueue store from INTERNAL__JOBS__DRIVER.
// Domain repositories always use PRIMARY; only the queue substrate changes.
//
// The queue is the jobmachine service behind the Naoki bridge. The Postgres
// driver resolves its connection through pg.Conn, so a transaction carried in
// the context (an enqueue atomic with the ticket transition that causes it) is
// joined.
func buildJobQueue(driver string, pg *postgresql.Client) (output.JobQueue, error) {
	switch strings.TrimSpace(strings.ToLower(driver)) {
	case "", "pgsql":
		return jobmachinebridge.New(jobmachinepg.New(pg.DB, jobmachinepg.WithConn(func(ctx context.Context) jobmachinepg.Querier {
			return pg.Conn(ctx)
		}))), nil
	case "memory":
		fmt.Fprintln(os.Stderr, "bootstrap: WARNING INTERNAL__JOBS__DRIVER=memory"+
			" — queue is process-local and non-durable; domain TX rollback does not undo enqueues")
		return jobmachinebridge.New(jobmachinememory.New()), nil
	default:
		return nil, fmt.Errorf("unsupported INTERNAL__JOBS__DRIVER %q (want pgsql or memory)", driver)
	}
}
