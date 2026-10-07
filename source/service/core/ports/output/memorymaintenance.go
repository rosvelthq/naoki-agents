package output

import (
	"context"
	"time"
)

// MemoryMaintenance is a global maintenance-only port. Never hand it to an
// agent or use case: organization-scoped repositories remain the only memory
// access available on request paths.
type MemoryMaintenance interface {
	// ArchiveUnused archives lessons and facts unused since cutoff. Maps and
	// repo-doc summaries are read by sessions, which do not count uses; they
	// are replaced when stale and archived when the repository is unlinked.
	ArchiveUnused(ctx context.Context, cutoff time.Time, limit int) (int, error)
	ArchiveHarmful(ctx context.Context, limit int) (int, error)
	ArchiveUnlinked(ctx context.Context, limit int) (int, error)
	DeleteArchived(ctx context.Context, cutoff time.Time, limit int) (int, error)
}
