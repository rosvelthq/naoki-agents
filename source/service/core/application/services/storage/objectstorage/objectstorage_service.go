// Package objectstorage implements interfaces.ObjectStorageService: it stitches
// the ObjectStore (bytes) to the stg_buckets / stg_objects repositories
// (metadata) and serves reads as signed URLs (D-27, D-28). Placement follows
// RSC-01 (group "storage", service "objectstorage"); no business logic beyond
// coordinating the three ports lives here.
package objectstorage

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// DefaultSignedURLTTL is the lifetime of the short-lived read URLs the service
// mints. Short by design for privacy/compliance (D-27).
const DefaultSignedURLTTL = 15 * time.Minute

// Service coordinates the object store and the metadata repositories.
type Service struct {
	store   output.ObjectStore
	objects output.ObjectRepository
	buckets output.BucketRepository
	ttl     time.Duration
}

var _ interfaces.ObjectStorageService = (*Service)(nil)

// NewService wires the service. A zero ttl falls back to DefaultSignedURLTTL.
// The three ports are required: the service dereferences them on every call, so
// a nil is a wiring error that must fail loudly at startup, not at request time
// (RSC-04).
func NewService(
	store output.ObjectStore,
	objects output.ObjectRepository,
	buckets output.BucketRepository,
	ttl time.Duration,
) *Service {
	if store == nil {
		panic("objectstorage: object store is required")
	}
	if objects == nil {
		panic("objectstorage: object repository is required")
	}
	if buckets == nil {
		panic("objectstorage: bucket repository is required")
	}
	if ttl <= 0 {
		ttl = DefaultSignedURLTTL
	}
	return &Service{store: store, objects: objects, buckets: buckets, ttl: ttl}
}
