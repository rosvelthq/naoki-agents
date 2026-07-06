package objectstorage

import (
	"context"
	"fmt"
)

// SignedURL resolves the object and its bucket, then mints a short-lived signed
// URL to the bytes (D-27).
func (s *Service) SignedURL(ctx context.Context, objectID string) (string, error) {
	obj, err := s.objects.GetByID(ctx, objectID)
	if err != nil {
		return "", fmt.Errorf("get object: %w", err)
	}
	bucket, err := s.buckets.GetByID(ctx, obj.BucketID)
	if err != nil {
		return "", fmt.Errorf("get bucket: %w", err)
	}
	url, err := s.store.SignedURL(ctx, bucket.StorageName, obj.ObjectKey, s.ttl)
	if err != nil {
		return "", fmt.Errorf("sign object url: %w", err)
	}
	return url, nil
}
