package interfaces

import "context"

// PlatformSeedingService makes mem_plt_memories match the notes embedded in the
// binary. Sync is idempotent: a second run over the same notes changes
// nothing. Concurrent instances are serialized by a database lock; the loser
// returns Skipped. An empty seed set is an error, never an instruction to
// archive everything.
type PlatformSeedingService interface {
	Sync(ctx context.Context) (PlatformSeedResult, error)
}

type PlatformSeedResult struct {
	// Upserted counts notes inserted, changed or restored.
	Upserted int
	// Archived counts notes whose seed file is gone.
	Archived int
	// Skipped is true when another instance held the lock.
	Skipped bool
}
