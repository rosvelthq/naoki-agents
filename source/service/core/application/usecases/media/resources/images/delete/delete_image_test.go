package delete_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/media/library/mediatest"
	"naokiagents/service/core/application/usecases/media/mediaerrs"
	"naokiagents/service/core/application/usecases/media/resources/images/delete"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/image"
)

func okTx() *testutil.MockTxManager {
	return &testutil.MockTxManager{
		BeginFn: func(ctx context.Context) (context.Context, *testutil.MockTx, error) {
			return ctx, &testutil.MockTx{
				CommitFn:   func() error { return nil },
				RollbackFn: func() error { return nil },
			}, nil
		},
	}
}

func TestExecute_HappyPath(t *testing.T) {
	var metaDeleted, blobDeleted string
	images := &mediatest.FakeImageRepository{
		GetByIDFn: func(_ context.Context, id string) (*image.Image, error) {
			return &image.Image{ID: id, ObjectPath: "org-1/USER_AVATAR/" + id}, nil
		},
		DeleteFn: func(_ context.Context, id string) error { metaDeleted = id; return nil },
	}
	blob := &mediatest.FakeBlobStore{
		DeleteFn: func(_ context.Context, key string) error { blobDeleted = key; return nil },
	}
	uc := delete.NewUseCase(images, blob, okTx())

	if _, err := uc.Execute(context.Background(), delete.Command{ImageID: "img-1"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if metaDeleted != "img-1" {
		t.Fatalf("metadata delete id = %q", metaDeleted)
	}
	if blobDeleted != "org-1/USER_AVATAR/img-1" {
		t.Fatalf("blob delete key = %q", blobDeleted)
	}
}

func TestExecute_NotFound(t *testing.T) {
	images := &mediatest.FakeImageRepository{
		GetByIDFn: func(_ context.Context, _ string) (*image.Image, error) { return nil, nil },
	}
	uc := delete.NewUseCase(images, &mediatest.FakeBlobStore{}, okTx())

	_, err := uc.Execute(context.Background(), delete.Command{ImageID: "missing"})
	if !errors.Is(err, mediaerrs.ErrImageNotFound) {
		t.Fatalf("expected ErrImageNotFound, got %v", err)
	}
}
