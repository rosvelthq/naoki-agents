package setentityimage_test

import (
	"context"
	"io"
	"strings"
	"testing"

	"naokiagents/service/core/application/usecases/media/library/mediatest"
	deleteimage "naokiagents/service/core/application/usecases/media/resources/images/delete"
	"naokiagents/service/core/application/usecases/media/resources/images/setentityimage"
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

func TestExecute_UploadsSetsAndReplaces(t *testing.T) {
	created := 0
	var deleted []string
	var setKind image.OwnerKind
	var setImageID string

	blob := &mediatest.FakeBlobStore{
		PutFn:    func(context.Context, string, io.Reader, string, int64) error { return nil },
		DeleteFn: func(context.Context, string) error { return nil },
	}
	images := &mediatest.FakeImageRepository{
		CreateFn: func(context.Context, image.Image) (string, error) { created++; return "img-new", nil },
		GetByIDFn: func(_ context.Context, id string) (*image.Image, error) {
			return &image.Image{ID: id, ObjectPath: "org-1/AGENT_IMAGE/" + id}, nil
		},
		DeleteFn: func(_ context.Context, id string) error { deleted = append(deleted, id); return nil },
	}
	entities := &mediatest.FakeEntityImageRepository{
		SetFn: func(_ context.Context, kind image.OwnerKind, _, imageID string) (string, error) {
			setKind, setImageID = kind, imageID
			return "img-old", nil
		},
	}

	up := upload.NewUseCase(blob, images, mediatest.FakeOrg{OrgID: "org-1"}, okTx(), "media")
	rm := deleteimage.NewUseCase(images, blob, okTx())
	uc := setentityimage.NewUseCase(up, entities, rm)

	resp, err := uc.Execute(context.Background(), setentityimage.Command{
		Kind:        string(image.OwnerAgentImage),
		OwnerID:     "agent-1",
		ContentType: "image/png",
		Size:        1024,
		Data:        strings.NewReader("bytes"),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ImageID != "img-new" {
		t.Fatalf("image id = %q", resp.ImageID)
	}
	if setKind != image.OwnerAgentImage || setImageID != "img-new" {
		t.Fatalf("pointer set to (%s,%s)", setKind, setImageID)
	}
	if len(deleted) != 1 || deleted[0] != "img-old" {
		t.Fatalf("expected old image img-old deleted, got %v", deleted)
	}
}

func TestExecute_RejectsAttachmentKind(t *testing.T) {
	up := upload.NewUseCase(&mediatest.FakeBlobStore{}, &mediatest.FakeImageRepository{}, mediatest.FakeOrg{OrgID: "org-1"}, okTx(), "media")
	rm := deleteimage.NewUseCase(&mediatest.FakeImageRepository{}, &mediatest.FakeBlobStore{}, okTx())
	uc := setentityimage.NewUseCase(up, &mediatest.FakeEntityImageRepository{}, rm)

	_, err := uc.Execute(context.Background(), setentityimage.Command{
		Kind:        string(image.OwnerProjectAttachment),
		OwnerID:     "p-1",
		ContentType: "image/png",
		Size:        10,
		Data:        strings.NewReader("x"),
	})
	if err == nil {
		t.Fatal("expected rejection of a non-single-image kind")
	}
}
