package interfaces

import (
	"context"

	"naokiagents/service/core/domain/repoimagebuild"
)

// EnvironmentImagesService resolves current preview images and requests rebuilds.
// Resolve refreshes the stored digest and returns a pullable reference; registry
// failures are errors, not cache misses. RequestRebuild reuses active evaluations
// and the queue's atomic idempotency key for concurrent preview requests.
type EnvironmentImagesService interface {
	Resolve(ctx context.Context, build repoimagebuild.Build) (ref string, found bool, err error)
	RequestRebuild(ctx context.Context, organizationID, repositoryID string) error
}
