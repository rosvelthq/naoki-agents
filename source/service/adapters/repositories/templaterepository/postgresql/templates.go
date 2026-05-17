package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/template"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.TemplateRepository = (*Repository)(nil)

// Repository implements output.TemplateRepository against PostgreSQL.
type Repository struct {
	pg *postgresql.Client
}

// NewRepository returns a Repository backed by the given PostgreSQL client.
func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

// Create inserts a new template and returns its ID.
func (r *Repository) Create(ctx context.Context, t template.Template) (string, error) {
	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO vcs_templates
			(package_id, version, name, description, stacks, naokifile, installation,
			 published_at, deprecated_at, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, now(), now())
		 RETURNING id`,
		t.PackageID, t.Version, t.Name, t.Description,
		t.Stacks, t.Naokifile, t.Installation,
		t.PublishedAt, t.DeprecatedAt,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("create template: %w", err)
	}
	return id, nil
}

// GetByID returns a template by its row ID.
func (r *Repository) GetByID(ctx context.Context, id string) (*template.Template, error) {
	var t template.Template
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, package_id, version, name, description, stacks, naokifile,
		        installation, published_at, deprecated_at, created_at, updated_at
		 FROM vcs_templates
		 WHERE id = $1`,
		id,
	).Scan(&t.ID, &t.PackageID, &t.Version, &t.Name, &t.Description,
		&t.Stacks, &t.Naokifile, &t.Installation,
		&t.PublishedAt, &t.DeprecatedAt, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get template by id: %w", err)
	}
	return &t, nil
}

// GetLatestByPackageID returns the latest published, non-deprecated version
// for a package_id. Returns nil when no published version exists.
func (r *Repository) GetLatestByPackageID(ctx context.Context, packageID string) (*template.Template, error) {
	var t template.Template
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, package_id, version, name, description, stacks, naokifile,
		        installation, published_at, deprecated_at, created_at, updated_at
		 FROM vcs_templates
		 WHERE package_id = $1
		   AND published_at IS NOT NULL
		   AND deprecated_at IS NULL
		 ORDER BY version DESC
		 LIMIT 1`,
		packageID,
	).Scan(&t.ID, &t.PackageID, &t.Version, &t.Name, &t.Description,
		&t.Stacks, &t.Naokifile, &t.Installation,
		&t.PublishedAt, &t.DeprecatedAt, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get latest template by package_id: %w", err)
	}
	return &t, nil
}

// GetByPackageIDAndVersion returns a specific version of a template.
func (r *Repository) GetByPackageIDAndVersion(ctx context.Context, packageID string, version int) (*template.Template, error) {
	var t template.Template
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, package_id, version, name, description, stacks, naokifile,
		        installation, published_at, deprecated_at, created_at, updated_at
		 FROM vcs_templates
		 WHERE package_id = $1 AND version = $2`,
		packageID, version,
	).Scan(&t.ID, &t.PackageID, &t.Version, &t.Name, &t.Description,
		&t.Stacks, &t.Naokifile, &t.Installation,
		&t.PublishedAt, &t.DeprecatedAt, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get template by package_id and version: %w", err)
	}
	return &t, nil
}

// ListLatest returns the latest published, non-deprecated version per
// package_id, optionally filtered by stacks containment.
func (r *Repository) ListLatest(ctx context.Context, stacksFilter template.Stacks, offset, limit int) ([]template.Template, int, error) {
	// Base query: latest published, non-deprecated version per package_id.
	//
	// NB: when stacksFilter is present, $1 is the filter array and
	// LIMIT/OFFSET use $2/$3. When absent, LIMIT/OFFSET use $1/$2.
	// Update argIdx computation below if you add more WHERE clauses.
	baseQuery := `
		FROM vcs_templates t
		WHERE t.id = (
			SELECT t2.id FROM vcs_templates t2
			WHERE t2.package_id = t.package_id
			  AND t2.published_at IS NOT NULL
			  AND t2.deprecated_at IS NULL
			ORDER BY t2.version DESC
			LIMIT 1
		)`
	args := []any{}

	if len(stacksFilter) > 0 {
		baseQuery += ` AND t.stacks @> $1`
		args = append(args, stacksFilter)
	}

	// Count.
	var total int
	countQuery := "SELECT COUNT(*) " + baseQuery
	argIdx := len(args)
	if err := r.pg.Conn(ctx).QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count latest vcs_templates: %w", err)
	}

	// Fetch page.
	selectQuery := `
		SELECT t.id, t.package_id, t.version, t.name, t.description,
		       t.stacks, t.naokifile, t.installation,
		       t.published_at, t.deprecated_at, t.created_at, t.updated_at
		` + baseQuery + ` ORDER BY t.created_at DESC`

	args = append(args, limit, offset)
	selectQuery += fmt.Sprintf(" LIMIT $%d OFFSET $%d", argIdx+1, argIdx+2)

	rows, err := r.pg.Conn(ctx).QueryContext(ctx, selectQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list latest vcs_templates: %w", err)
	}
	defer rows.Close()

	var out []template.Template
	for rows.Next() {
		var t template.Template
		if err := rows.Scan(
			&t.ID, &t.PackageID, &t.Version, &t.Name, &t.Description,
			&t.Stacks, &t.Naokifile, &t.Installation,
			&t.PublishedAt, &t.DeprecatedAt, &t.CreatedAt, &t.UpdatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("scan template: %w", err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate vcs_templates: %w", err)
	}
	return out, total, nil
}

// ListVersions returns all versions of a package_id, newest first.
func (r *Repository) ListVersions(ctx context.Context, packageID string) ([]template.Template, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, package_id, version, name, description, stacks, naokifile,
		        installation, published_at, deprecated_at, created_at, updated_at
		 FROM vcs_templates
		 WHERE package_id = $1
		 ORDER BY version DESC`,
		packageID,
	)
	if err != nil {
		return nil, fmt.Errorf("list template versions: %w", err)
	}
	defer rows.Close()

	var out []template.Template
	for rows.Next() {
		var t template.Template
		if err := rows.Scan(
			&t.ID, &t.PackageID, &t.Version, &t.Name, &t.Description,
			&t.Stacks, &t.Naokifile, &t.Installation,
			&t.PublishedAt, &t.DeprecatedAt, &t.CreatedAt, &t.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan template version: %w", err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate template versions: %w", err)
	}
	return out, nil
}

// Deprecate marks all versions of a package_id as deprecated.
func (r *Repository) Deprecate(ctx context.Context, packageID string) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE vcs_templates SET deprecated_at = now(), updated_at = now()
		 WHERE package_id = $1 AND deprecated_at IS NULL`,
		packageID,
	)
	if err != nil {
		return fmt.Errorf("deprecate template: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("template package %s not found or already deprecated", packageID)
	}
	return nil
}
