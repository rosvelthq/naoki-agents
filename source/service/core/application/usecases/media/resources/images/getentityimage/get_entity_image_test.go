package getentityimage_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/media/library/mediatest"
	"naokiagents/service/core/application/usecases/media/mediaerrs"
	"naokiagents/service/core/application/usecases/media/resources/images/getentityimage"
	getsignedurl "naokiagents/service/core/application/usecases/media/resources/images/getsignedurl"
	"naokiagents/service/core/domain/image"
)

func TestExecute_ResolvesAndSigns(t *testing.T) {
	entities := &mediatest.FakeEntityImageRepository{
		GetFn: func(context.Context, image.OwnerKind, string) (string, error) { return "img-1", nil },
	}
	images := &mediatest.FakeImageRepository{
		GetByIDFn: func(_ context.Context, id string) (*image.Image, error) {
			return &image.Image{ID: id, ObjectPath: "org-1/ORG_LOGO/" + id}, nil
		},
	}
	blob := &mediatest.FakeBlobStore{
		SignedURLFn: func(_ context.Context, key string, _ time.Duration) (string, error) { return "https://s/" + key, nil },
	}
	signed := getsignedurl.NewUseCase(images, blob, time.Minute)
	uc := getentityimage.NewUseCase(entities, signed)

	resp, err := uc.Execute(context.Background(), getentityimage.Command{Kind: string(image.OwnerOrgLogo), OwnerID: "org-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ImageID != "img-1" || resp.URL != "https://s/org-1/ORG_LOGO/img-1" {
		t.Fatalf("resp = %+v", resp)
	}
}

func TestExecute_NoImageSet(t *testing.T) {
	entities := &mediatest.FakeEntityImageRepository{
		GetFn: func(context.Context, image.OwnerKind, string) (string, error) { return "", nil },
	}
	signed := getsignedurl.NewUseCase(&mediatest.FakeImageRepository{}, &mediatest.FakeBlobStore{}, time.Minute)
	uc := getentityimage.NewUseCase(entities, signed)

	_, err := uc.Execute(context.Background(), getentityimage.Command{Kind: string(image.OwnerOrgLogo), OwnerID: "org-1"})
	if !errors.Is(err, mediaerrs.ErrImageNotFound) {
		t.Fatalf("expected ErrImageNotFound, got %v", err)
	}
}
