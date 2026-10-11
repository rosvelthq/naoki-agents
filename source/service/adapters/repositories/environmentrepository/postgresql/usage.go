package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

// UsageRepository reads preview usage by explicit organization, so it works
// from global services (entitlements, the reaper sweep) as well as scopes.
type UsageRepository struct {
	pg *postgresql.Client
}

var _ output.EnvironmentUsageRepository = (*UsageRepository)(nil)

func NewUsageRepository(pg *postgresql.Client) *UsageRepository {
	return &UsageRepository{pg: pg}
}

// syncUsageInterval keeps one open interval while the environment is RUNNING.
func (r *Repository) syncUsageInterval(ctx context.Context, environmentID string, running bool) error {
	if running {
		_, err := r.pg.Conn(ctx).ExecContext(ctx, `INSERT INTO orc_environment_usage
			(environment_id, organization_id, cpu_millis, memory_mib)
			SELECT id, organization_id, cpu_millis, memory_mib FROM orc_environments
			WHERE organization_id = $1 AND id = $2 AND cpu_millis IS NOT NULL AND memory_mib IS NOT NULL
			ON CONFLICT (environment_id) WHERE ended_at IS NULL DO NOTHING`, r.org.ID(), environmentID)
		if err != nil {
			return fmt.Errorf("open environment usage: %w", err)
		}
		return nil
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx, `UPDATE orc_environment_usage SET ended_at = now()
		WHERE organization_id = $1 AND environment_id = $2 AND ended_at IS NULL`, r.org.ID(), environmentID)
	if err != nil {
		return fmt.Errorf("close environment usage: %w", err)
	}
	return nil
}

func (r *UsageRepository) PreviewUsage(ctx context.Context, organizationID, excludeEnvironmentID string, periodStart, periodEnd time.Time) (output.EnvironmentUsage, error) {
	var usage output.EnvironmentUsage
	err := r.pg.Conn(ctx).QueryRowContext(ctx, `SELECT
		COALESCE((SELECT sum(cpu_millis) FROM orc_environments
			WHERE organization_id = $1 AND id::text <> $2 AND status IN ('BOOTING','RUNNING','REBOOTING')), 0),
		COALESCE((SELECT sum(memory_mib) FROM orc_environments
			WHERE organization_id = $1 AND id::text <> $2 AND status IN ('BOOTING','RUNNING','REBOOTING')), 0),
		COALESCE((SELECT sum(cpu_millis::double precision / 1000 *
			EXTRACT(EPOCH FROM (LEAST(COALESCE(ended_at, now()), $4) - GREATEST(started_at, $3))))
			FROM orc_environment_usage
			WHERE organization_id = $1 AND started_at < $4 AND COALESCE(ended_at, now()) > $3), 0)`,
		organizationID, excludeEnvironmentID, periodStart, periodEnd,
	).Scan(&usage.ConcurrentCPUMillis, &usage.ConcurrentMemoryMiB, &usage.VCPUSeconds)
	if err != nil {
		return output.EnvironmentUsage{}, fmt.Errorf("preview usage: %w", err)
	}
	return usage, nil
}

func (r *UsageRepository) PreviewGrace(ctx context.Context, organizationID string) (*time.Time, error) {
	var overSince time.Time
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT over_since FROM orc_org_preview_grace WHERE organization_id = $1`, organizationID).Scan(&overSince)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get preview grace: %w", err)
	}
	return &overSince, nil
}

func (r *UsageRepository) SetPreviewGrace(ctx context.Context, organizationID string, overSince time.Time) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx, `INSERT INTO orc_org_preview_grace (organization_id, over_since)
		VALUES ($1, $2) ON CONFLICT (organization_id) DO NOTHING`, organizationID, overSince)
	if err != nil {
		return fmt.Errorf("set preview grace: %w", err)
	}
	return nil
}

func (r *UsageRepository) ClearPreviewGrace(ctx context.Context, organizationID string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM orc_org_preview_grace WHERE organization_id = $1`, organizationID)
	if err != nil {
		return fmt.Errorf("clear preview grace: %w", err)
	}
	return nil
}

func (r *UsageRepository) ListRunningEnvironments(ctx context.Context, organizationID string) ([]output.RunningEnvironment, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx, `SELECT id, COALESCE(ticket_id::text, '') FROM orc_environments
		WHERE organization_id = $1 AND status = 'RUNNING' ORDER BY created_at`, organizationID)
	if err != nil {
		return nil, fmt.Errorf("list running preview environments: %w", err)
	}
	defer rows.Close()
	var out []output.RunningEnvironment
	for rows.Next() {
		var env output.RunningEnvironment
		if err := rows.Scan(&env.ID, &env.TicketID); err != nil {
			return nil, err
		}
		out = append(out, env)
	}
	return out, rows.Err()
}

func (r *UsageRepository) ListOrganizationsWithRunningEnvironments(ctx context.Context) ([]string, error) {
	if _, err := r.pg.Conn(ctx).ExecContext(ctx, `UPDATE orc_environment_usage usage
		SET ended_at = GREATEST(usage.started_at, environment.updated_at)
		FROM orc_environments environment
		WHERE usage.environment_id = environment.id AND usage.ended_at IS NULL
			AND environment.status <> 'RUNNING'`); err != nil {
		return nil, fmt.Errorf("close dangling environment usage: %w", err)
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT DISTINCT organization_id FROM orc_environments WHERE status = 'RUNNING'`)
	if err != nil {
		return nil, fmt.Errorf("list organizations with running environments: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
