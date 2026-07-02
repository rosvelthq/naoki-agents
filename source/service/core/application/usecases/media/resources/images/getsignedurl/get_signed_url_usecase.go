package getsignedurl

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase resolves an image's metadata org-scoped, then asks the
// BlobStore for a short-lived signed download URL. Cross-org isolation is
// enforced by the repository: an id belonging to another org resolves to
// "not found" before any URL is minted.
type UseCase struct {
	images output.ImageRepository
	blob   output.BlobStore
	ttl    time.Duration
	now    func() time.Time
}

func NewUseCase(images output.ImageRepository, blob output.BlobStore, ttl time.Duration) *UseCase {
	return &UseCase{images: images, blob: blob, ttl: ttl, now: time.Now}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
