// Package mediatest holds in-package fakes for the media use-case tests
// (mirroring secretstest): function-field fakes for the BlobStore and
// ImageRepository ports plus a trivial CurrentOrganization.
package mediatest

import (
	"context"
	"io"
	"time"

	"naokiagents/service/core/domain/image"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

type FakeBlobStore struct {
	PutFn       func(ctx context.Context, key string, r io.Reader, contentType string, size int64) error
	SignedURLFn func(ctx context.Context, key string, ttl time.Duration) (string, error)
	DeleteFn    func(ctx context.Context, key string) error
}

var _ output.BlobStore = (*FakeBlobStore)(nil)

func (f *FakeBlobStore) Put(ctx context.Context, key string, r io.Reader, contentType string, size int64) error {
	if f.PutFn != nil {
		return f.PutFn(ctx, key, r, contentType, size)
	}
	return nil
}

func (f *FakeBlobStore) SignedURL(ctx context.Context, key string, ttl time.Duration) (string, error) {
	if f.SignedURLFn != nil {
		return f.SignedURLFn(ctx, key, ttl)
	}
	return "", nil
}

func (f *FakeBlobStore) Delete(ctx context.Context, key string) error {
	if f.DeleteFn != nil {
		return f.DeleteFn(ctx, key)
	}
	return nil
}

type FakeImageRepository struct {
	CreateFn      func(ctx context.Context, img image.Image) (string, error)
	GetByIDFn     func(ctx context.Context, id string) (*image.Image, error)
	ListByOwnerFn func(ctx context.Context, ref image.OwnerRef) ([]image.Image, error)
	DeleteFn      func(ctx context.Context, id string) error
}

var _ output.ImageRepository = (*FakeImageRepository)(nil)

func (f *FakeImageRepository) Create(ctx context.Context, img image.Image) (string, error) {
	if f.CreateFn != nil {
		return f.CreateFn(ctx, img)
	}
	return "", nil
}

func (f *FakeImageRepository) GetByID(ctx context.Context, id string) (*image.Image, error) {
	if f.GetByIDFn != nil {
		return f.GetByIDFn(ctx, id)
	}
	return nil, nil
}

func (f *FakeImageRepository) ListByOwner(ctx context.Context, ref image.OwnerRef) ([]image.Image, error) {
	if f.ListByOwnerFn != nil {
		return f.ListByOwnerFn(ctx, ref)
	}
	return nil, nil
}

func (f *FakeImageRepository) Delete(ctx context.Context, id string) error {
	if f.DeleteFn != nil {
		return f.DeleteFn(ctx, id)
	}
	return nil
}

type FakeEntityImageRepository struct {
	SetFn func(ctx context.Context, kind image.OwnerKind, ownerID, imageID string) (string, error)
	GetFn func(ctx context.Context, kind image.OwnerKind, ownerID string) (string, error)
}

var _ output.EntityImageRepository = (*FakeEntityImageRepository)(nil)

func (f *FakeEntityImageRepository) Set(ctx context.Context, kind image.OwnerKind, ownerID, imageID string) (string, error) {
	if f.SetFn != nil {
		return f.SetFn(ctx, kind, ownerID, imageID)
	}
	return "", nil
}

func (f *FakeEntityImageRepository) Get(ctx context.Context, kind image.OwnerKind, ownerID string) (string, error) {
	if f.GetFn != nil {
		return f.GetFn(ctx, kind, ownerID)
	}
	return "", nil
}

// FakeOrg is a fixed-id [input.CurrentOrganization].
type FakeOrg struct{ OrgID string }

var _ input.CurrentOrganization = FakeOrg{}

func (f FakeOrg) ID() string { return f.OrgID }
