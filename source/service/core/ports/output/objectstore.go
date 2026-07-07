package output

import (
	"context"
	"io"
	"time"
)

// ObjectStore is the physical object storage abstraction (Supabase Storage in
// production). It is bucket-aware and stateless with respect to the stg_*
// metadata tables — callers pass the resolved storage_name and object_key.
//
// Serving is signed-URL based (D-27): buckets are private and SignedURL returns
// a short-lived URL the browser downloads directly; the service never streams
// the bytes back through the API.
type ObjectStore interface {
	// EnsureBucket creates the bucket if it does not exist and is idempotent
	// (D-28). If the bucket can neither be created nor found, it returns an
	// error — uploads must fail loudly rather than succeed silently.
	EnsureBucket(ctx context.Context, storageName string) error

	// Store uploads content to (storageName, objectKey). size and contentType
	// describe the payload; the caller has already validated them against the
	// domain constraints (storageobject.ValidateImageUpload).
	Store(ctx context.Context, storageName, objectKey, contentType string, content io.Reader, size int64) error

	// SignedURL returns a short-lived signed URL to (storageName, objectKey)
	// valid for ttl (D-27).
	SignedURL(ctx context.Context, storageName, objectKey string, ttl time.Duration) (string, error)

	// Remove deletes the bytes at (storageName, objectKey). It is idempotent:
	// removing a missing object is not an error (reaper safety).
	Remove(ctx context.Context, storageName, objectKey string) error

	// ListBuckets returns the storage names of every bucket the store knows
	// about. The reaper filters these to the naoki-managed buckets before
	// sweeping for orphaned bytes (Entry 2).
	ListBuckets(ctx context.Context) ([]string, error)

	// List returns every stored object under prefix in the bucket, recursively
	// descending virtual folders. Keys are returned as full object_keys relative
	// to the bucket root. The reaper uses this to find bytes with no stg_objects
	// row (Entry 2).
	List(ctx context.Context, storageName, prefix string) ([]StoredObject, error)
}

// StoredObject is a single object as seen by the physical store (bytes), used by
// the reaper to reconcile storage against the stg_objects metadata (Entry 2).
type StoredObject struct {
	// Key is the full object_key relative to the bucket root
	// (e.g. "avatars/{account_id}/{object_id}").
	Key string
	// UpdatedAt is the object's last modification time; the reaper applies a
	// grace window against it so recent uploads are never swept.
	UpdatedAt time.Time
}
