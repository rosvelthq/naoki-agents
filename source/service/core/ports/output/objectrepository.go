package output

import (
	"context"
	"time"

	"naokiagents/service/core/domain/storageobject"
)

// ObjectRepository persists stg_objects metadata rows. The bytes themselves are
// written through ObjectStore; a row here is the source of truth for what an
// object is and which bucket holds it.
type ObjectRepository interface {
	// Create inserts an object metadata row and returns it with its generated
	// id and final object_key. The stored object_key is
	// keyPrefix + "/" + <generated id>, built atomically in one statement so
	// the key always embeds the row id (D-12). The caller has resolved
	// bucket_id and organization_id; obj.ObjectKey is ignored (the repo builds
	// it from keyPrefix).
	Create(ctx context.Context, keyPrefix string, obj storageobject.Object) (storageobject.Object, error)

	// GetByID resolves an object by id.
	GetByID(ctx context.Context, id string) (storageobject.Object, error)

	// Delete removes the metadata row. Callers must ensure no active pointer
	// still references it (see reaper contract).
	Delete(ctx context.Context, id string) error

	// ListCreatedBefore returns object rows created before cutoff, oldest first,
	// capped at limit. The reaper uses this to find upload leftovers; whether a
	// row still has an active pointer is checked per-module (no cross-prefix
	// SQL join) before Remove.
	ListCreatedBefore(ctx context.Context, cutoff time.Time, limit int) ([]storageobject.Object, error)

	// ExistsByObjectKey reports whether a metadata row exists for the given
	// object_key. The reaper uses it to detect storage bytes that have no
	// stg_objects row (Entry 2).
	ExistsByObjectKey(ctx context.Context, objectKey string) (bool, error)
}
