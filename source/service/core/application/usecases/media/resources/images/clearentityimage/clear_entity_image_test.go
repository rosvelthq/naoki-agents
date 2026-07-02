package clearentityimage_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/media/library/mediatest"
	"naokiagents/service/core/application/usecases/media/resources/images/clearentityimage"
	deleteimage "naokiagents/service/core/application/usecases/media/resources/images/delete"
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

func TestExecute_ClearsAndDeletes(t *testing.T) {
	var setTo string
	var deleted string
	entities := &mediatest.FakeEntityImageRepository{
		SetFn: func(_ context.Context, _ image.OwnerKind, _, imageID string) (string, error) {
			setTo = imageID
			return "img-old", nil
		},
	}
	images := &mediatest.FakeImageRepository{
		GetByIDFn: func(_ context.Context, id string) (*image.Image, error) {
			return &image.Image{ID: id, ObjectPath: "org-1/USER_AVATAR/" + id}, nil
		},
		DeleteFn: func(_ context.Context, id string) error { deleted = id; return nil },
	}
	blob := &mediatest.FakeBlobStore{DeleteFn: func(context.Context, string) error { return nil }}
	rm := deleteimage.NewUseCase(images, blob, okTx())
	uc := clearentityimage.NewUseCase(entities, rm)

	if _, err := uc.Execute(context.Background(), clearentityimage.Command{Kind: string(image.OwnerUserAvatar), OwnerID: "acct-1"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if setTo != "" {
		t.Fatalf("expected pointer cleared to empty, got %q", setTo)
	}
	if deleted != "img-old" {
		t.Fatalf("expected img-old deleted, got %q", deleted)
	}
}

func TestExecute_NoImage_NoDelete(t *testing.T) {
	entities := &mediatest.FakeEntityImageRepository{
		SetFn: func(context.Context, image.OwnerKind, string, string) (string, error) { return "", nil },
	}
	images := &mediatest.FakeImageRepository{
		DeleteFn: func(context.Context, string) error { t.Fatal("delete must not be called"); return nil },
	}
	rm := deleteimage.NewUseCase(images, &mediatest.FakeBlobStore{}, okTx())
	uc := clearentityimage.NewUseCase(entities, rm)

	if _, err := uc.Execute(context.Background(), clearentityimage.Command{Kind: string(image.OwnerUserAvatar), OwnerID: "acct-1"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
