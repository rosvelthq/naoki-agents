package objectstorage

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/storageobject"
)

// Store materializes the bucket, records metadata, and uploads the bytes. Order:
//  1. EnsureBucket — if the physical bucket cannot be created/found the upload
//     fails loudly (D-28).
//  2. Insert stg_objects — mints id and object_key = KeyPrefix/{id} (D-12).
//  3. Upload bytes to (storage_name, object_key). On upload failure the just
//     inserted row is best-effort deleted so it does not linger as an orphan;
//     the reaper is the backstop if that cleanup also fails.
func (s *Service) Store(ctx context.Context, req interfaces.StoreObjectRequest) (storageobject.Object, error) {
	if err := s.store.EnsureBucket(ctx, req.Bucket.StorageName); err != nil {
		return storageobject.Object{}, fmt.Errorf("ensure bucket: %w", err)
	}

	obj, err := s.objects.Create(ctx, req.KeyPrefix, storageobject.Object{
		BucketID:       req.Bucket.ID,
		OrganizationID: req.OrganizationID,
		ContentType:    req.ContentType,
		SizeBytes:      req.Size,
		UploadedBy:     req.UploadedBy,
	})
	if err != nil {
		return storageobject.Object{}, fmt.Errorf("record object metadata: %w", err)
	}

	if err := s.store.Store(ctx, req.Bucket.StorageName, obj.ObjectKey, req.ContentType, req.Content, req.Size); err != nil {
		// Best-effort: drop the metadata row we just created so a failed upload
		// does not leave an orphan. Ignore the delete error — the reaper cleans
		// up whatever survives.
		_ = s.objects.Delete(ctx, obj.ID)
		return storageobject.Object{}, fmt.Errorf("upload object bytes: %w", err)
	}

	return obj, nil
}
