package objectstorage

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/storageobject"
)

// Remove deletes the object bytes then the metadata row. It is idempotent: an
// already-missing object (metadata gone) is treated as success so replace and
// reaper paths can call it freely. The caller must ensure no active pointer
// still references the object.
func (s *Service) Remove(ctx context.Context, objectID string) error {
	obj, err := s.objects.GetByID(ctx, objectID)
	if err != nil {
		if errors.Is(err, storageobject.ErrObjectNotFound) {
			return nil
		}
		return fmt.Errorf("get object: %w", err)
	}
	bucket, err := s.buckets.GetByID(ctx, obj.BucketID)
	if err != nil {
		return fmt.Errorf("get bucket: %w", err)
	}
	// Bytes first (idempotent), then metadata. If byte removal fails we keep the
	// row so the operation can be retried rather than orphaning the bytes.
	if err := s.store.Remove(ctx, bucket.StorageName, obj.ObjectKey); err != nil {
		return fmt.Errorf("remove object bytes: %w", err)
	}
	if err := s.objects.Delete(ctx, objectID); err != nil {
		return fmt.Errorf("delete object metadata: %w", err)
	}
	return nil
}
