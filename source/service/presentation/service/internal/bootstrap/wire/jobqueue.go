package wire

import (
	"context"
	"fmt"
	"os"
	"strings"

	jobqueuememory "naokiagents/service/adapters/jobqueue/memory"
	jobqueuepg "naokiagents/service/adapters/jobqueue/postgresql"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

// buildJobQueue selects the JobQueue store from INTERNAL__JOBS__DRIVER.
// Domain repositories always use PRIMARY; only the queue substrate changes.
func buildJobQueue(driver string, pg *postgresql.Client) (output.JobQueue, error) {
	switch strings.TrimSpace(strings.ToLower(driver)) {
	case "", "pgsql":
		return jobqueuepg.NewRepository(pg), nil
	case "memory":
		fmt.Fprintln(os.Stderr, "bootstrap: WARNING INTERNAL__JOBS__DRIVER=memory"+
			" — queue is process-local and non-durable; domain TX rollback does not undo enqueues")
		q := jobqueuememory.New()
		if pg != nil && pg.DB != nil {
			// Same project→repo resolution the Postgres adapter embeds in SQL
			// (vcs_links), so ListActiveByProjectID keeps NAOKIFILE parity.
			q.ProjectRepos = linkRepositoryIDsByProject(pg)
		}
		return q, nil
	default:
		return nil, fmt.Errorf("unsupported INTERNAL__JOBS__DRIVER %q (want pgsql or memory)", driver)
	}
}

func linkRepositoryIDsByProject(pg *postgresql.Client) func(context.Context, string) ([]string, error) {
	return func(ctx context.Context, projectID string) ([]string, error) {
		if projectID == "" {
			return nil, nil
		}
		rows, err := pg.Conn(ctx).QueryContext(ctx,
			`SELECT repository_id::text FROM vcs_links WHERE project_id = $1::uuid`,
			projectID,
		)
		if err != nil {
			return nil, fmt.Errorf("list repository ids by project: %w", err)
		}
		defer rows.Close()

		var ids []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return nil, fmt.Errorf("scan repository id: %w", err)
			}
			ids = append(ids, id)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("iterate repository ids: %w", err)
		}
		return ids, nil
	}
}
