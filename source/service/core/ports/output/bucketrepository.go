package output

import (
	"context"

	"naokiagents/service/core/domain/storageobject"
)

// BucketRepository persists the stg_buckets catalogue (metadata only; physical
// buckets are managed through ObjectStore).
type BucketRepository interface {
	// GetByID resolves a bucket by its stg_buckets.id (used to derive the
	// storage_name for an object).
	GetByID(ctx context.Context, id string) (storageobject.Bucket, error)

	// GetPlatformBySlug resolves the platform bucket for a slug (MVP: "public").
	GetPlatformBySlug(ctx context.Context, slug string) (storageobject.Bucket, error)

	// GetByOrganization resolves the single bucket for an organization.
	GetByOrganization(ctx context.Context, organizationID string) (storageobject.Bucket, error)

	// EnsureForOrganization idempotently inserts the org's stg_buckets row and
	// returns it. Called inside the create-organization transaction as the
	// source of truth for the org bucket (D-28); the physical bucket is
	// materialized lazily via ObjectStore.EnsureBucket on first upload.
	EnsureForOrganization(ctx context.Context, organizationID string) (storageobject.Bucket, error)
}
