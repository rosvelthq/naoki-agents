package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.OrgSkillRepository = (*Repository)(nil)

type Repository struct {
	pg  *postgresql.Client
	org input.CurrentOrganization
}

func NewRepository(pg *postgresql.Client, org input.CurrentOrganization) *Repository {
	return &Repository{pg: pg, org: org}
}

func (r *Repository) Create(ctx context.Context, skill organization.Skill) (string, error) {
	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO org_skills (organization_id, name, description, content, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		r.org.ID(), skill.Name, skill.Description, skill.Content,
		skill.CreatedAt, skill.UpdatedAt,
	).Scan(&id)
	if err != nil {
		if postgresql.IsUniqueViolation(err) {
			return "", organization.ErrCatalogNameTaken
		}
		return "", fmt.Errorf("insert org skill: %w", err)
	}
	return id, nil
}

func (r *Repository) GetByID(ctx context.Context, id string) (*organization.Skill, error) {
	s, err := r.scanOne(ctx,
		`SELECT id, organization_id, name, description, content, created_at, updated_at
		 FROM org_skills WHERE id = $1 AND organization_id = $2`, id, r.org.ID())
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (r *Repository) ListByOrganization(ctx context.Context) ([]organization.Skill, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, organization_id, name, description, content, created_at, updated_at
		 FROM org_skills WHERE organization_id = $1 ORDER BY name ASC`, r.org.ID())
	if err != nil {
		return nil, fmt.Errorf("query org skills: %w", err)
	}
	defer rows.Close()
	var out []organization.Skill
	for rows.Next() {
		s, err := scanSkillRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) Update(ctx context.Context, skill organization.Skill) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE org_skills SET name = $1, description = $2, content = $3, updated_at = $4
		 WHERE id = $5 AND organization_id = $6`,
		skill.Name, skill.Description, skill.Content, skill.UpdatedAt, skill.ID, r.org.ID(),
	)
	if err != nil {
		return fmt.Errorf("update org skill: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("org skill not found: %s", skill.ID)
	}
	return nil
}

func (r *Repository) Delete(ctx context.Context, id string) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM org_skills WHERE id = $1 AND organization_id = $2`, id, r.org.ID())
	if err != nil {
		return fmt.Errorf("delete org skill: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("org skill not found: %s", id)
	}
	return nil
}

func (r *Repository) scanOne(ctx context.Context, query string, args ...any) (*organization.Skill, error) {
	row := r.pg.Conn(ctx).QueryRowContext(ctx, query, args...)
	s, err := scanSkillFromRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

type skillScanner interface {
	Scan(dest ...any) error
}

func scanSkillFromRow(row skillScanner) (organization.Skill, error) {
	var id, orgID, name, description, content string
	var createdAt, updatedAt time.Time
	if err := row.Scan(&id, &orgID, &name, &description, &content, &createdAt, &updatedAt); err != nil {
		return organization.Skill{}, err
	}
	return organization.Skill{
		ID: id, OrganizationID: orgID, Name: name, Description: description,
		Content: content, CreatedAt: createdAt, UpdatedAt: updatedAt,
	}, nil
}

func scanSkillRow(rows *sql.Rows) (organization.Skill, error) {
	return scanSkillFromRow(rows)
}
