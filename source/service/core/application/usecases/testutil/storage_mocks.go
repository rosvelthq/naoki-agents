package testutil

import (
	"context"
	"io"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/storageobject"
	"naokiagents/service/core/ports/output"
)

// MockObjectStore is a function-backed output.ObjectStore (the physical byte
// store). Unset hooks succeed with zero values so tests only wire what they
// assert on.
type MockObjectStore struct {
	EnsureBucketFn func(ctx context.Context, storageName string) error
	StoreFn        func(ctx context.Context, storageName, objectKey, contentType string, content io.Reader, size int64) error
	SignedURLFn    func(ctx context.Context, storageName, objectKey string, ttl time.Duration) (string, error)
	RemoveFn       func(ctx context.Context, storageName, objectKey string) error
	ListBucketsFn  func(ctx context.Context) ([]string, error)
	ListFn         func(ctx context.Context, storageName, prefix string) ([]output.StoredObject, error)
}

func (m *MockObjectStore) EnsureBucket(ctx context.Context, storageName string) error {
	if m.EnsureBucketFn != nil {
		return m.EnsureBucketFn(ctx, storageName)
	}
	return nil
}

func (m *MockObjectStore) Store(ctx context.Context, storageName, objectKey, contentType string, content io.Reader, size int64) error {
	if m.StoreFn != nil {
		return m.StoreFn(ctx, storageName, objectKey, contentType, content, size)
	}
	return nil
}

func (m *MockObjectStore) SignedURL(ctx context.Context, storageName, objectKey string, ttl time.Duration) (string, error) {
	if m.SignedURLFn != nil {
		return m.SignedURLFn(ctx, storageName, objectKey, ttl)
	}
	return "", nil
}

func (m *MockObjectStore) Remove(ctx context.Context, storageName, objectKey string) error {
	if m.RemoveFn != nil {
		return m.RemoveFn(ctx, storageName, objectKey)
	}
	return nil
}

func (m *MockObjectStore) ListBuckets(ctx context.Context) ([]string, error) {
	if m.ListBucketsFn != nil {
		return m.ListBucketsFn(ctx)
	}
	return nil, nil
}

func (m *MockObjectStore) List(ctx context.Context, storageName, prefix string) ([]output.StoredObject, error) {
	if m.ListFn != nil {
		return m.ListFn(ctx, storageName, prefix)
	}
	return nil, nil
}

var _ output.ObjectStore = (*MockObjectStore)(nil)

// MockBucketRepository is a function-backed output.BucketRepository.
type MockBucketRepository struct {
	GetByIDFn               func(ctx context.Context, id string) (storageobject.Bucket, error)
	GetPlatformBySlugFn     func(ctx context.Context, slug string) (storageobject.Bucket, error)
	GetByOrganizationFn     func(ctx context.Context, organizationID string) (storageobject.Bucket, error)
	EnsureForOrganizationFn func(ctx context.Context, organizationID string) (storageobject.Bucket, error)
}

func (m *MockBucketRepository) GetByID(ctx context.Context, id string) (storageobject.Bucket, error) {
	if m.GetByIDFn != nil {
		return m.GetByIDFn(ctx, id)
	}
	return storageobject.Bucket{}, nil
}

func (m *MockBucketRepository) GetPlatformBySlug(ctx context.Context, slug string) (storageobject.Bucket, error) {
	if m.GetPlatformBySlugFn != nil {
		return m.GetPlatformBySlugFn(ctx, slug)
	}
	return storageobject.Bucket{}, nil
}

func (m *MockBucketRepository) GetByOrganization(ctx context.Context, organizationID string) (storageobject.Bucket, error) {
	if m.GetByOrganizationFn != nil {
		return m.GetByOrganizationFn(ctx, organizationID)
	}
	return storageobject.Bucket{}, nil
}

func (m *MockBucketRepository) EnsureForOrganization(ctx context.Context, organizationID string) (storageobject.Bucket, error) {
	if m.EnsureForOrganizationFn != nil {
		return m.EnsureForOrganizationFn(ctx, organizationID)
	}
	return storageobject.Bucket{}, nil
}

var _ output.BucketRepository = (*MockBucketRepository)(nil)

// MockObjectRepository is a function-backed output.ObjectRepository.
type MockObjectRepository struct {
	CreateFn            func(ctx context.Context, keyPrefix string, obj storageobject.Object) (storageobject.Object, error)
	GetByIDFn           func(ctx context.Context, id string) (storageobject.Object, error)
	DeleteFn            func(ctx context.Context, id string) error
	ListCreatedBeforeFn func(ctx context.Context, cutoff time.Time, limit int) ([]storageobject.Object, error)
	ExistsByObjectKeyFn func(ctx context.Context, objectKey string) (bool, error)
}

func (m *MockObjectRepository) Create(ctx context.Context, keyPrefix string, obj storageobject.Object) (storageobject.Object, error) {
	if m.CreateFn != nil {
		return m.CreateFn(ctx, keyPrefix, obj)
	}
	return obj, nil
}

func (m *MockObjectRepository) GetByID(ctx context.Context, id string) (storageobject.Object, error) {
	if m.GetByIDFn != nil {
		return m.GetByIDFn(ctx, id)
	}
	return storageobject.Object{}, nil
}

func (m *MockObjectRepository) Delete(ctx context.Context, id string) error {
	if m.DeleteFn != nil {
		return m.DeleteFn(ctx, id)
	}
	return nil
}

func (m *MockObjectRepository) ListCreatedBefore(ctx context.Context, cutoff time.Time, limit int) ([]storageobject.Object, error) {
	if m.ListCreatedBeforeFn != nil {
		return m.ListCreatedBeforeFn(ctx, cutoff, limit)
	}
	return nil, nil
}

func (m *MockObjectRepository) ExistsByObjectKey(ctx context.Context, objectKey string) (bool, error) {
	if m.ExistsByObjectKeyFn != nil {
		return m.ExistsByObjectKeyFn(ctx, objectKey)
	}
	return false, nil
}

var _ output.ObjectRepository = (*MockObjectRepository)(nil)

// MockObjectStorageService is a function-backed interfaces.ObjectStorageService.
type MockObjectStorageService struct {
	StoreFn     func(ctx context.Context, req interfaces.StoreObjectRequest) (storageobject.Object, error)
	GetFn       func(ctx context.Context, objectID string) (storageobject.Object, error)
	SignedURLFn func(ctx context.Context, objectID string) (string, error)
	RemoveFn    func(ctx context.Context, objectID string) error
}

func (m *MockObjectStorageService) Store(ctx context.Context, req interfaces.StoreObjectRequest) (storageobject.Object, error) {
	if m.StoreFn != nil {
		return m.StoreFn(ctx, req)
	}
	return storageobject.Object{}, nil
}

func (m *MockObjectStorageService) Get(ctx context.Context, objectID string) (storageobject.Object, error) {
	if m.GetFn != nil {
		return m.GetFn(ctx, objectID)
	}
	return storageobject.Object{}, nil
}

func (m *MockObjectStorageService) SignedURL(ctx context.Context, objectID string) (string, error) {
	if m.SignedURLFn != nil {
		return m.SignedURLFn(ctx, objectID)
	}
	return "", nil
}

func (m *MockObjectStorageService) Remove(ctx context.Context, objectID string) error {
	if m.RemoveFn != nil {
		return m.RemoveFn(ctx, objectID)
	}
	return nil
}

var _ interfaces.ObjectStorageService = (*MockObjectStorageService)(nil)

// MockAccountAvatarPointer is a function-backed output.AccountAvatarPointer.
type MockAccountAvatarPointer struct {
	GetFn      func(ctx context.Context, accountID string) (string, error)
	GetBatchFn func(ctx context.Context, accountIDs []string) (map[string]string, error)
	SetFn      func(ctx context.Context, accountID string, objectID *string) error
}

func (m *MockAccountAvatarPointer) GetAccountAvatarObjectID(ctx context.Context, accountID string) (string, error) {
	if m.GetFn != nil {
		return m.GetFn(ctx, accountID)
	}
	return "", nil
}

func (m *MockAccountAvatarPointer) GetAccountAvatarObjectIDs(ctx context.Context, accountIDs []string) (map[string]string, error) {
	if m.GetBatchFn != nil {
		return m.GetBatchFn(ctx, accountIDs)
	}
	// Fall back to per-ID lookups so callers that only set GetFn keep working.
	out := make(map[string]string, len(accountIDs))
	for _, id := range accountIDs {
		objectID, err := m.GetAccountAvatarObjectID(ctx, id)
		if err != nil {
			return nil, err
		}
		if objectID != "" {
			out[id] = objectID
		}
	}
	return out, nil
}

func (m *MockAccountAvatarPointer) SetAccountAvatarObjectID(ctx context.Context, accountID string, objectID *string) error {
	if m.SetFn != nil {
		return m.SetFn(ctx, accountID, objectID)
	}
	return nil
}

var _ output.AccountAvatarPointer = (*MockAccountAvatarPointer)(nil)

// MockOrganizationLogoPointer is a function-backed output.OrganizationLogoPointer.
type MockOrganizationLogoPointer struct {
	GetFn func(ctx context.Context, organizationID string) (string, error)
	SetFn func(ctx context.Context, organizationID string, objectID *string) error
}

func (m *MockOrganizationLogoPointer) GetLogoObjectID(ctx context.Context, organizationID string) (string, error) {
	if m.GetFn != nil {
		return m.GetFn(ctx, organizationID)
	}
	return "", nil
}

func (m *MockOrganizationLogoPointer) SetLogoObjectID(ctx context.Context, organizationID string, objectID *string) error {
	if m.SetFn != nil {
		return m.SetFn(ctx, organizationID, objectID)
	}
	return nil
}

var _ output.OrganizationLogoPointer = (*MockOrganizationLogoPointer)(nil)

// MockAgentAvatarPointer is a function-backed output.AgentAvatarPointer.
type MockAgentAvatarPointer struct {
	GetFn      func(ctx context.Context, organizationID, agentID string) (string, error)
	GetBatchFn func(ctx context.Context, organizationID string, agentIDs []string) (map[string]string, error)
	SetFn      func(ctx context.Context, organizationID, agentID string, objectID *string) error
}

func (m *MockAgentAvatarPointer) GetAgentAvatarObjectID(ctx context.Context, organizationID, agentID string) (string, error) {
	if m.GetFn != nil {
		return m.GetFn(ctx, organizationID, agentID)
	}
	return "", nil
}

func (m *MockAgentAvatarPointer) GetAgentAvatarObjectIDs(ctx context.Context, organizationID string, agentIDs []string) (map[string]string, error) {
	if m.GetBatchFn != nil {
		return m.GetBatchFn(ctx, organizationID, agentIDs)
	}
	// Fall back to per-ID lookups so callers that only set GetFn keep working.
	out := make(map[string]string, len(agentIDs))
	for _, id := range agentIDs {
		objectID, err := m.GetAgentAvatarObjectID(ctx, organizationID, id)
		if err != nil {
			return nil, err
		}
		if objectID != "" {
			out[id] = objectID
		}
	}
	return out, nil
}

func (m *MockAgentAvatarPointer) SetAgentAvatarObjectID(ctx context.Context, organizationID, agentID string, objectID *string) error {
	if m.SetFn != nil {
		return m.SetFn(ctx, organizationID, agentID, objectID)
	}
	return nil
}

var _ output.AgentAvatarPointer = (*MockAgentAvatarPointer)(nil)
