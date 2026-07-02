package output

import (
	"context"

	"naokiagents/service/core/domain/image"
)

// EntityImageRepository manages the "single current image" pointer for
// the owners that have one (avatar, org logo, agent image — see
// [image.SingleImageKinds]). It is org-scoped: the pointer column and the
// referenced image both live in the bound organization, enforced by a
// composite foreign key.
//
// It is deliberately separate from [ImageRepository]: that port owns
// image rows; this one owns the entity→image links, keyed by owner kind.
type EntityImageRepository interface {
	// Set points the entity identified by (kind, ownerID) at imageID and
	// returns the previously referenced image id (empty when there was
	// none). An empty imageID clears the pointer. Kind must be one of
	// [image.SingleImageKinds].
	Set(ctx context.Context, kind image.OwnerKind, ownerID, imageID string) (previous string, err error)

	// Get returns the image id the entity currently points at, or "" when
	// unset (or when the entity does not exist in the bound org).
	Get(ctx context.Context, kind image.OwnerKind, ownerID string) (string, error)
}
