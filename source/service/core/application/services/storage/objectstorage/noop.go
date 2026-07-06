package objectstorage

import (
	"context"
	"errors"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/storageobject"
)

// ErrStorageDisabled is returned by NoopService for operations that require a
// real object store. Read paths treat it (like any signing failure) as "no
// URL" and carry on.
var ErrStorageDisabled = errors.New("object storage is disabled")

// NoopService is an interfaces.ObjectStorageService that stores nothing. It is
// wired on the read paths (org detail, member/agent lists) when object storage
// is disabled, so those use cases depend on a real, non-nil capability instead
// of scattering `if images == nil` guards (RUC-03). Every read reports "no
// object": SignedURL and Get fail, so best-effort avatar/logo embedding simply
// omits URLs. Store is never reached on read paths and fails loudly if it is.
type NoopService struct{}

var _ interfaces.ObjectStorageService = NoopService{}

func (NoopService) Store(context.Context, interfaces.StoreObjectRequest) (storageobject.Object, error) {
	return storageobject.Object{}, ErrStorageDisabled
}

func (NoopService) Get(context.Context, string) (storageobject.Object, error) {
	return storageobject.Object{}, storageobject.ErrObjectNotFound
}

func (NoopService) SignedURL(context.Context, string) (string, error) {
	return "", ErrStorageDisabled
}

func (NoopService) Remove(context.Context, string) error { return nil }
