package blockerlab

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"database/sql"

	"naokiagents/scripts/service-seed/internal/wiring"
)

// enqueueEvaluationJob inserts a TICKETS_EVALUATION row matching jobsgen /
// the live enqueue use case. Re-running is a no-op when an active row exists.
func enqueueEvaluationJob(ctx context.Context, deps *wiring.Deps, ticketID, projectID, orgID string) error {
	jobKey := "org:" + orgID + ":ticket:" + ticketID + ":tickets_evaluation"
	lockKey := "org:" + orgID + ":project:" + projectID
	// Same keys the live enqueue declares (job.TicketKey / job.ProjectKey).
	// Sent as an array literal so any database/sql driver takes it (pgx
	// accepts a []string; the rest do not). Ids carry no commas or quotes.
	keys := "{ticket:" + ticketID + ",project:" + projectID + "}"
	payload, err := json.Marshal(map[string][]string{"tickets": {ticketID}})
	if err != nil {
		return fmt.Errorf("marshal payload: %w", err)
	}
	const q = `
		INSERT INTO orc_jobs (
			organization_id, kind, payload, idempotency, lock_key, keys,
			status, attempt, max_attempts, created_at, updated_at
		) VALUES ($1::uuid, 'TICKETS_EVALUATION', $2, $3, NULLIF($4, ''), $5::text[], 'QUEUED', 1, 3, now(), now())
		ON CONFLICT (idempotency)
			WHERE idempotency IS NOT NULL AND status IN ('QUEUED', 'RUNNING')
			DO NOTHING`
	if _, err := deps.DB.ExecContext(ctx, q, orgID, payload, jobKey, lockKey, keys); err != nil {
		return fmt.Errorf("insert evaluation job: %w", err)
	}
	return nil
}

func lookupProjectID(ctx context.Context, deps *wiring.Deps, orgName, projectName string) (string, error) {
	var id string
	err := deps.DB.QueryRowContext(ctx,
		`SELECT p.id
		   FROM prj_projects p
		   JOIN org_organizations o ON o.id = p.organization_id
		  WHERE o.name = $1 AND p.name = $2
		  LIMIT 1`,
		orgName, projectName,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("%w: project %q in org %q", errNotFound, projectName, orgName)
	}
	if err != nil {
		return "", err
	}
	return id, nil
}

func clearBlockedByRelation(ctx context.Context, deps *wiring.Deps, dependentID, blockerID string) error {
	_, err := deps.DB.ExecContext(ctx,
		`DELETE FROM tkt_relations
		  WHERE type = 'BLOCKED_BY'
		    AND from_ticket_id = $1
		    AND to_ticket_id = $2`,
		dependentID, blockerID,
	)
	if err != nil {
		return fmt.Errorf("clear BLOCKED_BY: %w", err)
	}
	return nil
}
