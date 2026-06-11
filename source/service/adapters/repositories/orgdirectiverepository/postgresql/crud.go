package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"naokiagents/service/core/domain/organization"
	"naokiagents/service/infrastructure/postgresql"
)

func (r *Repository) Create(ctx context.Context, d organization.Directive) (string, error) {
	agents, projects, repos, globs, jobKinds, err := relToColumns(d.Rel)
	if err != nil {
		return "", fmt.Errorf("marshal rel: %w", err)
	}
	var id string
	err = r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO org_directives (
			organization_id, kind, name, description, content,
			rel_agents, rel_projects, rel_repositories, rel_globs, rel_job_kinds,
			created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		RETURNING id`,
		d.OrganizationID, string(d.Kind), d.Name, d.Description, d.Content,
		agents, projects, repos, globs, jobKinds, d.CreatedAt, d.UpdatedAt,
	).Scan(&id)
	if err != nil {
		if postgresql.IsUniqueViolation(err) {
			return "", organization.ErrCatalogNameTaken
		}
		return "", fmt.Errorf("insert org directive: %w", err)
	}
	return id, nil
}

func (r *Repository) GetByID(ctx context.Context, organizationID, id string) (*organization.Directive, error) {
	return r.scanOne(ctx,
		`SELECT id, organization_id, kind, name, description, content,
			rel_agents, rel_projects, rel_repositories, rel_globs, rel_job_kinds,
			created_at, updated_at
		 FROM org_directives WHERE id = $1 AND organization_id = $2`,
		id, organizationID,
	)
}

func (r *Repository) ListByOrganization(ctx context.Context, organizationID string) ([]organization.Directive, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, organization_id, kind, name, description, content,
			rel_agents, rel_projects, rel_repositories, rel_globs, rel_job_kinds,
			created_at, updated_at
		 FROM org_directives WHERE organization_id = $1 ORDER BY name ASC`,
		organizationID,
	)
	if err != nil {
		return nil, fmt.Errorf("query org directives: %w", err)
	}
	defer rows.Close()
	var out []organization.Directive
	for rows.Next() {
		d, err := scanDirectiveRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *Repository) Update(ctx context.Context, d organization.Directive) error {
	agents, projects, repos, globs, jobKinds, err := relToColumns(d.Rel)
	if err != nil {
		return fmt.Errorf("marshal rel: %w", err)
	}
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE org_directives SET
			kind = $1, name = $2, description = $3, content = $4,
			rel_agents = $5, rel_projects = $6, rel_repositories = $7,
			rel_globs = $8, rel_job_kinds = $9, updated_at = $10
		 WHERE id = $11 AND organization_id = $12`,
		string(d.Kind), d.Name, d.Description, d.Content,
		agents, projects, repos, globs, jobKinds, d.UpdatedAt, d.ID, d.OrganizationID,
	)
	if err != nil {
		return fmt.Errorf("update org directive: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("org directive not found: %s", d.ID)
	}
	return nil
}

func (r *Repository) Delete(ctx context.Context, organizationID, id string) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM org_directives WHERE id = $1 AND organization_id = $2`,
		id, organizationID,
	)
	if err != nil {
		return fmt.Errorf("delete org directive: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("org directive not found: %s", id)
	}
	return nil
}

func (r *Repository) scanOne(ctx context.Context, query string, args ...any) (*organization.Directive, error) {
	row := r.pg.Conn(ctx).QueryRowContext(ctx, query, args...)
	d, err := scanDirectiveFromRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

type directiveScanner interface {
	Scan(dest ...any) error
}

func scanDirectiveFromRow(row directiveScanner) (organization.Directive, error) {
	var (
		id, orgID, kind, name, description, content string
		agents, projects, repos, globs, jobKinds       []byte
		createdAt, updatedAt                           time.Time
	)
	if err := row.Scan(
		&id, &orgID, &kind, &name, &description, &content,
		&agents, &projects, &repos, &globs, &jobKinds, &createdAt, &updatedAt,
	); err != nil {
		return organization.Directive{}, err
	}
	rel, err := relFromColumns(agents, projects, repos, globs, jobKinds)
	if err != nil {
		return organization.Directive{}, fmt.Errorf("unmarshal rel: %w", err)
	}
	return organization.Directive{
		ID: id, OrganizationID: orgID, Kind: organization.DirectiveKind(kind),
		Name: name, Description: description, Content: content, Rel: rel,
		CreatedAt: createdAt, UpdatedAt: updatedAt,
	}, nil
}

func scanDirectiveRow(rows *sql.Rows) (organization.Directive, error) {
	return scanDirectiveFromRow(rows)
}
