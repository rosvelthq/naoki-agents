package set_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	set "naokiagents/service/core/application/usecases/identity/resources/avatars/set"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/storageobject"
)

func newUC(objects interfaces.ObjectStorageService, buckets *testutil.MockBucketRepository, ptr *testutil.MockAccountAvatarPointer) *set.UseCase {
	return set.NewUseCase(objects, buckets, ptr)
}

func platformBucket() *testutil.MockBucketRepository {
	return &testutil.MockBucketRepository{
		GetPlatformBySlugFn: func(_ context.Context, slug string) (storageobject.Bucket, error) {
			return storageobject.Bucket{ID: "b1", ScopeKind: storageobject.ScopePlatform, Slug: slug, StorageName: storageobject.PlatformPublicStorageName}, nil
		},
	}
}

func TestSet_RejectsBadMIME(t *testing.T) {
	uc := newUC(&testutil.MockObjectStorageService{}, platformBucket(), &testutil.MockAccountAvatarPointer{})
	_, err := uc.Execute(context.Background(), set.Command{AccountID: "acc-1", ContentType: "application/pdf", Size: 10, Content: strings.NewReader("x")})
	if !errors.Is(err, storageobject.ErrUnsupportedContentType) {
		t.Fatalf("want ErrUnsupportedContentType, got %v", err)
	}
}

func TestSet_StoresAndRepoints(t *testing.T) {
	var setTo *string
	removed := ""
	objects := &testutil.MockObjectStorageService{
		StoreFn:     func(_ context.Context, req interfaces.StoreObjectRequest) (storageobject.Object, error) {
			if req.KeyPrefix != "avatars/acc-1" {
				t.Fatalf("prefix = %q", req.KeyPrefix)
			}
			return storageobject.Object{ID: "obj-new"}, nil
		},
		SignedURLFn: func(_ context.Context, id string) (string, error) { return "https://signed/" + id, nil },
		RemoveFn:    func(_ context.Context, id string) error { removed = id; return nil },
	}
	ptr := &testutil.MockAccountAvatarPointer{
		GetFn: func(_ context.Context, _ string) (string, error) { return "obj-old", nil },
		SetFn: func(_ context.Context, _ string, id *string) error { setTo = id; return nil },
	}
	uc := newUC(objects, platformBucket(), ptr)
	resp, err := uc.Execute(context.Background(), set.Command{AccountID: "acc-1", ContentType: "image/png", Size: 100, Content: strings.NewReader("x")})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ObjectID != "obj-new" || setTo == nil || *setTo != "obj-new" {
		t.Fatalf("pointer not set to new object: %+v setTo=%v", resp, setTo)
	}
	if removed != "obj-old" {
		t.Fatalf("old object not removed, got %q", removed)
	}
}
