package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/output"
)

const (
	environmentColumns = `id, organization_id, project_id, ticket_id, repository_id, branch,
		image_digest, status, app_status, app_error, phase, last_error, expires_at, cpu_millis, memory_mib, created_by, created_at, updated_at`

	endpointColumns = `id, environment_id, container_name, host_port, container_port, container_ref, created_at, updated_at`
)

func (r *Repository) Insert(ctx context.Context, p environment.Environment) (*environment.Environment, error) {
	// RETURNING reads the same columns as every other read, so it goes through
	// the same scanner: nullable columns (phase, ticket_id, ...) are handled once.
	row := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO orc_environments (
			organization_id, project_id, ticket_id, repository_id, branch,
			image_digest, status, app_status, app_error, last_error, expires_at, created_by
		) VALUES ($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''),NULLIF($9,''),$10,$11,$12)
		RETURNING `+environmentColumns,
		r.org.ID(), p.ProjectID, nullIfEmpty(p.TicketID), p.RepositoryID, p.Branch,
		p.ImageDigest, string(p.Status), string(p.AppStatus), p.AppError, p.LastError, p.ExpiresAt, nullIfEmpty(p.CreatedBy),
	)
	out, err := scanEnvironment(row)
	if err != nil {
		return nil, fmt.Errorf("insert environment: %w", err)
	}
	return &out, nil
}

func (r *Repository) GetByID(ctx context.Context, id string) (*environment.Environment, error) {
	return r.scanOne(ctx,
		`SELECT `+environmentColumns+` FROM orc_environments WHERE organization_id = $1 AND id = $2`,
		r.org.ID(), id,
	)
}

func (r *Repository) GetActiveByTicketID(ctx context.Context, ticketID string) (*environment.Environment, error) {
	return r.scanOne(ctx,
		`SELECT `+environmentColumns+`
		 FROM orc_environments
		 WHERE organization_id = $1 AND ticket_id = $2
		   AND status NOT IN ('STOPPED','ERROR')
		 LIMIT 1`,
		r.org.ID(), ticketID,
	)
}

func (r *Repository) List(ctx context.Context, filter output.EnvironmentListFilter) ([]environment.Environment, int, error) {
	args := []any{r.org.ID()}
	where := `organization_id = $1`
	if filter.TicketID != "" {
		args = append(args, filter.TicketID)
		where += fmt.Sprintf(" AND ticket_id = $%d", len(args))
	}
	if filter.ProjectID != "" {
		args = append(args, filter.ProjectID)
		where += fmt.Sprintf(" AND project_id = $%d", len(args))
	}
	args = append(args, filter.Offset, filter.Limit)
	q := fmt.Sprintf(
		`SELECT %s, count(*) OVER() AS total FROM orc_environments WHERE %s ORDER BY created_at DESC OFFSET $%d LIMIT NULLIF($%d, 0)`,
		environmentColumns, where, len(args)-1, len(args),
	)
	rows, err := r.pg.Conn(ctx).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list environments: %w", err)
	}
	defer rows.Close()

	var items []environment.Environment
	var total int
	for rows.Next() {
		p, t, err := scanEnvironmentRow(rows)
		if err != nil {
			return nil, 0, err
		}
		total = t
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate environments: %w", err)
	}
	return items, total, nil
}

func (r *Repository) Update(ctx context.Context, p environment.Environment) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE orc_environments SET
			status = $3, image_digest = $4, app_status = NULLIF($5,''), app_error = NULLIF($6,''),
			last_error = $7, expires_at = $8,
			cpu_millis = COALESCE($9, cpu_millis), memory_mib = COALESCE($10, memory_mib), updated_at = now()
		 WHERE organization_id = $1 AND id = $2`,
		r.org.ID(), p.ID, string(p.Status), p.ImageDigest, string(p.AppStatus), p.AppError,
		p.LastError, p.ExpiresAt, p.CPUMillis, p.MemoryMiB,
	)
	if err != nil {
		return fmt.Errorf("update environment: %w", err)
	}
	return r.syncUsageInterval(ctx, p.ID, p.Status == environment.StatusRunning)
}

func (r *Repository) SetPhase(ctx context.Context, id string, phase environment.Phase) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE orc_environments SET phase = NULLIF($3,''), updated_at = now()
		 WHERE organization_id = $1 AND id = $2`,
		r.org.ID(), id, string(phase),
	)
	if err != nil {
		return fmt.Errorf("set environment phase: %w", err)
	}
	return nil
}

func (r *Repository) ReplaceEndpoints(ctx context.Context, environmentID string, endpoints []environment.Endpoint) error {
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM orc_environment_endpoints WHERE environment_id = $1`, environmentID); err != nil {
		return fmt.Errorf("delete endpoints: %w", err)
	}
	// Stamp created_at in slice order. Postgres now() is transaction-stable and route
	// ids are random UUIDs, so DEFAULT timestamps + ORDER BY id would scramble the
	// entry-last order boot wrote (PickEntryEndpoint / OrderEndpointsEntryLast).
	base := time.Now().UTC()
	for i, ep := range endpoints {
		ts := base.Add(time.Duration(i) * time.Microsecond)
		if strings.TrimSpace(ep.ID) != "" {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO orc_environment_endpoints (id, environment_id, container_name, host_port, container_port, container_ref, created_at, updated_at)
				 VALUES ($1,$2,$3,$4,$5,$6,$7,$7)`,
				ep.ID, environmentID, ep.ContainerName, ep.HostPort, ep.ContainerPort, ep.ContainerRef, ts,
			); err != nil {
				return fmt.Errorf("insert endpoint %s:%d: %w", ep.ContainerName, ep.HostPort, err)
			}
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO orc_environment_endpoints (environment_id, container_name, host_port, container_port, container_ref, created_at, updated_at)
			 VALUES ($1,$2,$3,$4,$5,$6,$6)`,
			environmentID, ep.ContainerName, ep.HostPort, ep.ContainerPort, ep.ContainerRef, ts,
		); err != nil {
			return fmt.Errorf("insert endpoint %s:%d: %w", ep.ContainerName, ep.HostPort, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit endpoints: %w", err)
	}
	return nil
}

func (r *Repository) ListEndpointsByEnvironmentID(ctx context.Context, environmentID string) ([]environment.Endpoint, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT `+endpointColumns+` FROM orc_environment_endpoints WHERE environment_id = $1 ORDER BY created_at ASC, container_name, id`,
		environmentID,
	)
	if err != nil {
		return nil, fmt.Errorf("list endpoints: %w", err)
	}
	defer rows.Close()
	var out []environment.Endpoint
	for rows.Next() {
		ep, err := scanEndpoint(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ep)
	}
	return out, rows.Err()
}

func (r *Repository) GetEndpoint(ctx context.Context, environmentID, containerName string, hostPort int) (*environment.Endpoint, error) {
	row := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT `+endpointColumns+` FROM orc_environment_endpoints
		 WHERE environment_id = $1 AND container_name = $2 AND host_port = $3`,
		environmentID, containerName, hostPort,
	)
	ep, err := scanEndpoint(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &ep, nil
}

func (r *Repository) DeleteEndpointsByEnvironmentID(ctx context.Context, environmentID string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM orc_environment_endpoints WHERE environment_id = $1`, environmentID,
	)
	if err != nil {
		return fmt.Errorf("delete endpoints: %w", err)
	}
	return nil
}

func (r *Repository) scanOne(ctx context.Context, q string, args ...any) (*environment.Environment, error) {
	row := r.pg.Conn(ctx).QueryRowContext(ctx, q, args...)
	p, err := scanEnvironment(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &p, nil
}

type scannable interface {
	Scan(dest ...any) error
}

func scanEnvironment(row scannable) (environment.Environment, error) {
	var p environment.Environment
	var ticketID, createdBy sql.NullString
	var expiresAt sql.NullTime
	var status string
	var appStatus, appError, phase sql.NullString
	err := row.Scan(
		&p.ID, &p.OrganizationID, &p.ProjectID, &ticketID, &p.RepositoryID, &p.Branch,
		&p.ImageDigest, &status, &appStatus, &appError, &phase, &p.LastError, &expiresAt, &p.CPUMillis, &p.MemoryMiB, &createdBy, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return environment.Environment{}, fmt.Errorf("scan environment: %w", err)
	}
	p.Status = environment.Status(status)
	p.AppStatus = environment.AppStatus(appStatus.String)
	p.AppError = appError.String
	p.Phase = environment.Phase(phase.String)
	p.TicketID = ticketID.String
	p.CreatedBy = createdBy.String
	if expiresAt.Valid {
		t := expiresAt.Time
		p.ExpiresAt = &t
	}
	return p, nil
}

func scanEnvironmentRow(rows *sql.Rows) (environment.Environment, int, error) {
	var p environment.Environment
	var ticketID, createdBy sql.NullString
	var expiresAt sql.NullTime
	var status string
	var appStatus, appError, phase sql.NullString
	var total int
	err := rows.Scan(
		&p.ID, &p.OrganizationID, &p.ProjectID, &ticketID, &p.RepositoryID, &p.Branch,
		&p.ImageDigest, &status, &appStatus, &appError, &phase, &p.LastError, &expiresAt, &p.CPUMillis, &p.MemoryMiB, &createdBy, &p.CreatedAt, &p.UpdatedAt, &total,
	)
	if err != nil {
		return environment.Environment{}, 0, fmt.Errorf("scan environment row: %w", err)
	}
	p.Status = environment.Status(status)
	p.AppStatus = environment.AppStatus(appStatus.String)
	p.AppError = appError.String
	p.Phase = environment.Phase(phase.String)
	p.TicketID = ticketID.String
	p.CreatedBy = createdBy.String
	if expiresAt.Valid {
		t := expiresAt.Time
		p.ExpiresAt = &t
	}
	return p, total, nil
}

func scanEndpoint(row scannable) (environment.Endpoint, error) {
	var ep environment.Endpoint
	err := row.Scan(
		&ep.ID, &ep.EnvironmentID, &ep.ContainerName, &ep.HostPort, &ep.ContainerPort, &ep.ContainerRef, &ep.CreatedAt, &ep.UpdatedAt,
	)
	if err != nil {
		return environment.Endpoint{}, fmt.Errorf("scan endpoint: %w", err)
	}
	return ep, nil
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
