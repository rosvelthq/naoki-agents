// Package postgresql implements output.BucketRepository over stg_buckets.
package postgresql

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/service/core/domain/storageobject"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.BucketRepository = (*Repository)(nil)

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

const selectColumns = `id, scope_kind, organization_id, slug, storage_name, created_at`

func scanBucket(row interface {
	Scan(dest ...any) error
}) (storageobject.Bucket, error) {
	var (
		b      storageobject.Bucket
		orgID  sql.NullString
		slug   sql.NullString
		scope  string
	)
	if err := row.Scan(&b.ID, &scope, &orgID, &slug, &b.StorageName, &b.CreatedAt); err != nil {
		return storageobject.Bucket{}, err
	}
	b.ScopeKind = storageobject.ScopeKind(scope)
	b.OrganizationID = orgID.String
	b.Slug = slug.String
	return b, nil
}

func (r *Repository) GetByID(ctx context.Context, id string) (storageobject.Bucket, error) {
	b, err := scanBucket(r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT `+selectColumns+` FROM stg_buckets WHERE id = $1`, id))
	if err == sql.ErrNoRows {
		return storageobject.Bucket{}, storageobject.ErrBucketNotFound
	}
	if err != nil {
		return storageobject.Bucket{}, fmt.Errorf("query bucket by id: %w", err)
	}
	return b, nil
}

func (r *Repository) GetPlatformBySlug(ctx context.Context, slug string) (storageobject.Bucket, error) {
	b, err := scanBucket(r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT `+selectColumns+` FROM stg_buckets
		 WHERE scope_kind = 'PLATFORM' AND slug = $1`, slug))
	if err == sql.ErrNoRows {
		return storageobject.Bucket{}, storageobject.ErrBucketNotFound
	}
	if err != nil {
		return storageobject.Bucket{}, fmt.Errorf("query platform bucket: %w", err)
	}
	return b, nil
}

func (r *Repository) GetByOrganization(ctx context.Context, organizationID string) (storageobject.Bucket, error) {
	b, err := scanBucket(r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT `+selectColumns+` FROM stg_buckets
		 WHERE scope_kind = 'ORGANIZATION' AND organization_id = $1`, organizationID))
	if err == sql.ErrNoRows {
		return storageobject.Bucket{}, storageobject.ErrBucketNotFound
	}
	if err != nil {
		return storageobject.Bucket{}, fmt.Errorf("query organization bucket: %w", err)
	}
	return b, nil
}

// EnsureForOrganization idempotently inserts the org's stg_buckets row (source
// of truth, D-28) and returns it. Safe to call inside the create-organization
// transaction and again on demand.
func (r *Repository) EnsureForOrganization(ctx context.Context, organizationID string) (storageobject.Bucket, error) {
	storageName := storageobject.OrganizationStorageName(organizationID)
	if _, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO stg_buckets (scope_kind, organization_id, storage_name)
		 VALUES ('ORGANIZATION', $1, $2)
		 ON CONFLICT (organization_id) WHERE scope_kind = 'ORGANIZATION' DO NOTHING`,
		organizationID, storageName,
	); err != nil {
		return storageobject.Bucket{}, fmt.Errorf("ensure organization bucket: %w", err)
	}
	return r.GetByOrganization(ctx, organizationID)
}
