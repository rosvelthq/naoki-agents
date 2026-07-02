package getsignedurl_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/media/library/mediatest"
	"naokiagents/service/core/application/usecases/media/mediaerrs"
	"naokiagents/service/core/application/usecases/media/resources/images/getsignedurl"
	"naokiagents/service/core/domain/image"
	"naokiagents/service/core/ports/output"
)

func TestExecute_HappyPath(t *testing.T) {
	var signedKey string
	images := &mediatest.FakeImageRepository{
		GetByIDFn: func(_ context.Context, id string) (*image.Image, error) {
			return &image.Image{ID: id, ObjectPath: "org-1/USER_AVATAR/" + id}, nil
		},
	}
	blob := &mediatest.FakeBlobStore{
		SignedURLFn: func(_ context.Context, key string, _ time.Duration) (string, error) {
			signedKey = key
			return "https://signed/" + key, nil
		},
	}
	uc := getsignedurl.NewUseCase(images, blob, 60*time.Second)

	resp, err := uc.Execute(context.Background(), getsignedurl.Command{ImageID: "img-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if signedKey != "org-1/USER_AVATAR/img-1" {
		t.Fatalf("signed key = %q", signedKey)
	}
	if resp.URL != "https://signed/org-1/USER_AVATAR/img-1" {
		t.Fatalf("url = %q", resp.URL)
	}
	if resp.ExpiresAt.IsZero() {
		t.Fatal("expected non-zero ExpiresAt")
	}
}

func TestExecute_NotFound(t *testing.T) {
	images := &mediatest.FakeImageRepository{
		GetByIDFn: func(_ context.Context, _ string) (*image.Image, error) { return nil, nil },
	}
	uc := getsignedurl.NewUseCase(images, &mediatest.FakeBlobStore{}, time.Minute)

	_, err := uc.Execute(context.Background(), getsignedurl.Command{ImageID: "missing"})
	if !errors.Is(err, mediaerrs.ErrImageNotFound) {
		t.Fatalf("expected ErrImageNotFound, got %v", err)
	}
}

func TestExecute_ObjectGoneMapsToNotFound(t *testing.T) {
	images := &mediatest.FakeImageRepository{
		GetByIDFn: func(_ context.Context, id string) (*image.Image, error) {
			return &image.Image{ID: id, ObjectPath: "org-1/USER_AVATAR/" + id}, nil
		},
	}
	blob := &mediatest.FakeBlobStore{
		SignedURLFn: func(_ context.Context, _ string, _ time.Duration) (string, error) {
			return "", output.ErrObjectNotFound
		},
	}
	uc := getsignedurl.NewUseCase(images, blob, time.Minute)

	_, err := uc.Execute(context.Background(), getsignedurl.Command{ImageID: "img-1"})
	if !errors.Is(err, mediaerrs.ErrImageNotFound) {
		t.Fatalf("expected ErrImageNotFound, got %v", err)
	}
}
