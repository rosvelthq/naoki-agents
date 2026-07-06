package objectstorage_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	objectstorage "naokiagents/service/core/application/services/storage/objectstorage"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/storageobject"
)

// [RSC-04] Required ports must fail at wiring time, not at request time.
func TestNewService_PanicsOnNilPorts(t *testing.T) {
	store := &testutil.MockObjectStore{}
	objects := &testutil.MockObjectRepository{}
	buckets := &testutil.MockBucketRepository{}

	cases := []struct {
		name            string
		buildWithNilArg func()
	}{
		{"nil store", func() { objectstorage.NewService(nil, objects, buckets, 0) }},
		{"nil objects", func() { objectstorage.NewService(store, nil, buckets, 0) }},
		{"nil buckets", func() { objectstorage.NewService(store, objects, nil, 0) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic for %s", tc.name)
				}
			}()
			tc.buildWithNilArg()
		})
	}
}

// Store inserts the metadata row before uploading bytes; if the upload fails the
// row must be deleted so a failed upload never lingers as an orphan.
func TestStore_RollsBackMetadataOnUploadFailure(t *testing.T) {
	deletedID := ""
	objects := &testutil.MockObjectRepository{
		CreateFn: func(_ context.Context, _ string, _ storageobject.Object) (storageobject.Object, error) {
			return storageobject.Object{ID: "obj-1", ObjectKey: "logo/obj-1"}, nil
		},
		DeleteFn: func(_ context.Context, id string) error { deletedID = id; return nil },
	}
	store := &testutil.MockObjectStore{
		StoreFn: func(context.Context, string, string, string, io.Reader, int64) error {
			return errors.New("upload boom")
		},
	}
	svc := objectstorage.NewService(store, objects, &testutil.MockBucketRepository{}, 0)

	_, err := svc.Store(context.Background(), interfaces.StoreObjectRequest{
		Bucket:      storageobject.Bucket{ID: "b1", StorageName: "bucket-1"},
		KeyPrefix:   "logo",
		ContentType: "image/png",
		Size:        3,
		Content:     strings.NewReader("png"),
	})
	if err == nil {
		t.Fatal("expected upload error")
	}
	if deletedID != "obj-1" {
		t.Fatalf("expected metadata row obj-1 to be deleted, got %q", deletedID)
	}
}

// SignedURL forwards the configured TTL to the byte store; a zero TTL falls back
// to the default.
func TestSignedURL_UsesConfiguredTTL(t *testing.T) {
	objects := &testutil.MockObjectRepository{
		GetByIDFn: func(_ context.Context, id string) (storageobject.Object, error) {
			return storageobject.Object{ID: id, BucketID: "b1", ObjectKey: "logo/" + id}, nil
		},
	}
	buckets := &testutil.MockBucketRepository{
		GetByIDFn: func(_ context.Context, _ string) (storageobject.Bucket, error) {
			return storageobject.Bucket{ID: "b1", StorageName: "bucket-1"}, nil
		},
	}

	var seenTTL time.Duration
	store := &testutil.MockObjectStore{
		SignedURLFn: func(_ context.Context, _, _ string, ttl time.Duration) (string, error) {
			seenTTL = ttl
			return "https://signed", nil
		},
	}

	svc := objectstorage.NewService(store, objects, buckets, 7*time.Minute)
	if _, err := svc.SignedURL(context.Background(), "obj-1"); err != nil {
		t.Fatal(err)
	}
	if seenTTL != 7*time.Minute {
		t.Fatalf("ttl = %v, want 7m", seenTTL)
	}

	svcDefault := objectstorage.NewService(store, objects, buckets, 0)
	if _, err := svcDefault.SignedURL(context.Background(), "obj-1"); err != nil {
		t.Fatal(err)
	}
	if seenTTL != objectstorage.DefaultSignedURLTTL {
		t.Fatalf("ttl = %v, want default %v", seenTTL, objectstorage.DefaultSignedURLTTL)
	}
}

// Remove is idempotent: an already-gone object (no metadata row) is a success so
// replace and reaper paths can call it freely.
func TestRemove_IdempotentWhenObjectMissing(t *testing.T) {
	byteRemoveCalled := false
	objects := &testutil.MockObjectRepository{
		GetByIDFn: func(_ context.Context, _ string) (storageobject.Object, error) {
			return storageobject.Object{}, storageobject.ErrObjectNotFound
		},
	}
	store := &testutil.MockObjectStore{
		RemoveFn: func(context.Context, string, string) error { byteRemoveCalled = true; return nil },
	}
	svc := objectstorage.NewService(store, objects, &testutil.MockBucketRepository{}, 0)

	if err := svc.Remove(context.Background(), "gone"); err != nil {
		t.Fatalf("expected nil error for missing object, got %v", err)
	}
	if byteRemoveCalled {
		t.Fatal("byte store should not be touched when metadata is already gone")
	}
}
