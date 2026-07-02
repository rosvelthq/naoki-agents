package upload_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"naokiagents/service/core/application/usecases/media/library/mediatest"
	"naokiagents/service/core/application/usecases/media/resources/images/upload"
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
	var (
		gotKey, gotType string
		created         image.Image
	)
	blob := &mediatest.FakeBlobStore{
		PutFn: func(_ context.Context, key string, _ io.Reader, contentType string, _ int64) error {
			gotKey, gotType = key, contentType
			return nil
		},
	}
	images := &mediatest.FakeImageRepository{
		CreateFn: func(_ context.Context, img image.Image) (string, error) {
			created = img
			return "img-1", nil
		},
	}
	uc := upload.NewUseCase(blob, images, mediatest.FakeOrg{OrgID: "org-1"}, okTx(), "media")

	resp, err := uc.Execute(context.Background(), upload.Command{
		OwnerKind:   string(image.OwnerUserAvatar),
		OwnerID:     "acct-1",
		ContentType: "image/png",
		Size:        1024,
		Data:        strings.NewReader("bytes"),
		UploadedBy:  "acct-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ID != "img-1" {
		t.Fatalf("id = %q", resp.ID)
	}
	if gotKey != "org-1/USER_AVATAR/img-1" {
		t.Fatalf("object key = %q", gotKey)
	}
	if gotType != "image/png" {
		t.Fatalf("content type = %q", gotType)
	}
	if created.Bucket != "media" || created.UploadedBy != "acct-1" {
		t.Fatalf("created = %+v", created)
	}
}

func TestExecute_CompensatesOnPutFailure(t *testing.T) {
	var deleted string
	blob := &mediatest.FakeBlobStore{
		PutFn: func(_ context.Context, _ string, _ io.Reader, _ string, _ int64) error {
			return errors.New("storage down")
		},
	}
	images := &mediatest.FakeImageRepository{
		CreateFn: func(_ context.Context, _ image.Image) (string, error) { return "img-1", nil },
		DeleteFn: func(_ context.Context, id string) error { deleted = id; return nil },
	}
	uc := upload.NewUseCase(blob, images, mediatest.FakeOrg{OrgID: "org-1"}, okTx(), "media")

	_, err := uc.Execute(context.Background(), upload.Command{
		OwnerKind:   string(image.OwnerUserAvatar),
		OwnerID:     "acct-1",
		ContentType: "image/png",
		Size:        1024,
		Data:        strings.NewReader("bytes"),
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if deleted != "img-1" {
		t.Fatalf("expected compensating delete of img-1, got %q", deleted)
	}
}

func TestExecute_ValidationRejected(t *testing.T) {
	uc := upload.NewUseCase(&mediatest.FakeBlobStore{}, &mediatest.FakeImageRepository{}, mediatest.FakeOrg{OrgID: "org-1"}, okTx(), "media")
	_, err := uc.Execute(context.Background(), upload.Command{
		OwnerKind:   "BOGUS",
		OwnerID:     "acct-1",
		ContentType: "image/png",
		Size:        10,
		Data:        strings.NewReader("x"),
	})
	if err == nil {
		t.Fatal("expected validation error for unknown owner kind")
	}
}
