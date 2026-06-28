package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/job"
)

// ListActiveByProjectID returns the QUEUED/RUNNING jobs associated with a
// project, newest first. REPOSITORY_INITIALIZATION rows carry project_id in
// their payload (the repo link does not exist yet while they run), whereas
// NAOKIFILE_EVALUATION rows reference a repository_id linked to the project
// through vcs_links.
func (r *Repository) ListActiveByProjectID(ctx context.Context, projectID string) ([]job.Job, error) {
	const listSQL = `
		SELECT ` + jobColumns + `
		FROM orc_jobs
		WHERE status IN ('QUEUED', 'RUNNING')
		  AND (
		        (kind = 'REPOSITORY_INITIALIZATION' AND payload ->> 'project_id' = $1)
		     OR (kind = 'NAOKIFILE_EVALUATION' AND payload ->> 'repository_id' IN (
		            SELECT repository_id::text FROM vcs_links WHERE project_id = $1::uuid
		        ))
		      )
		ORDER BY created_at DESC`

	rows, err := r.pg.Conn(ctx).QueryContext(ctx, listSQL, projectID)
	if err != nil {
		return nil, fmt.Errorf("list active jobs by project: %w", err)
	}
	defer rows.Close()

	var out []job.Job
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list active jobs by project: rows: %w", err)
	}
	return out, nil
}
