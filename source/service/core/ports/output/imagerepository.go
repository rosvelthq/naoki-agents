package output

import (
	"context"

	"naokiagents/service/core/domain/image"
)

// ImageRepository is the org-scoped store of image metadata. Every
// method is bound to a single organization at construction (like
// [ProjectEnvRepository]): the organization_id is never a parameter, and
// every query filters on it, so an image created under one org is
// invisible to every other. This is the primary cross-org isolation
// boundary; the object-path prefix is defense in depth on top of it.
type ImageRepository interface {
	// Create inserts img under the bound organization and returns the
	// generated id. object_path is derived by the store from the id, so
	// it need not be set on img.
	Create(ctx context.Context, img image.Image) (string, error)

	// GetByID returns the image with id within the bound organization, or
	// (nil, nil) when no such row exists — including when the id belongs
	// to another org. Absence is not an error.
	GetByID(ctx context.Context, id string) (*image.Image, error)

	// ListByOwner returns every image owned by ref within the bound
	// organization, ordered by creation time.
	ListByOwner(ctx context.Context, ref image.OwnerRef) ([]image.Image, error)

	// Delete removes the image with id within the bound organization.
	// Idempotent: deleting a missing or cross-org id returns nil.
	Delete(ctx context.Context, id string) error
}
