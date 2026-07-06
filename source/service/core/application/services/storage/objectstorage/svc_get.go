package objectstorage

import (
	"context"

	"naokiagents/service/core/domain/storageobject"
)

// Get returns object metadata by id (storageobject.ErrObjectNotFound if absent).
func (s *Service) Get(ctx context.Context, objectID string) (storageobject.Object, error) {
	return s.objects.GetByID(ctx, objectID)
}
