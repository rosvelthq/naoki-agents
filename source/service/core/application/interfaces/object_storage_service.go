package interfaces

import (
	"context"
	"io"

	"naokiagents/service/core/domain/storageobject"
)

// ObjectStorageService coordinates the ObjectStore (bytes) and the stg_*
// repositories (metadata) behind one capability: put an object, read it back as
// a signed URL, and remove it. Use cases inject this contract; the concrete
// implementation lives in services/storage/objectstorage.
type ObjectStorageService interface {
	// Store ensures the bucket exists (D-28), inserts the stg_objects row (which
	// mints the id and object_key), then uploads the bytes. It returns the
	// persisted object. The caller has already validated content type and size
	// against storageobject.ValidateImageUpload.
	Store(ctx context.Context, req StoreObjectRequest) (storageobject.Object, error)

	// Get returns object metadata by id.
	Get(ctx context.Context, objectID string) (storageobject.Object, error)

	// SignedURL returns a short-lived signed URL for reading the object (D-27).
	SignedURL(ctx context.Context, objectID string) (string, error)

	// Remove deletes the object bytes and metadata row. The caller must have
	// ensured no active pointer still references it.
	Remove(ctx context.Context, objectID string) error
}

// StoreObjectRequest is the input to ObjectStorageService.Store. Bucket is the
// resolved target bucket (the caller decides platform vs organization);
// KeyPrefix is the virtual folder (e.g. "avatars/{account_id}") to which the
// service appends "/{object_id}".
type StoreObjectRequest struct {
	Bucket         storageobject.Bucket
	KeyPrefix      string
	OrganizationID string
	ContentType    string
	Size           int64
	Content        io.Reader
	UploadedBy     string
}
