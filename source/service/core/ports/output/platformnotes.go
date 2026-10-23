package output

import (
	"context"

	"naokiagents/service/core/domain/memory"
)

// PlatformNoteReader reads Naoki's own notes (mem_plt_memories). It serves
// agents, so PRIVATE notes are included; a UI must go through a reader that
// filters on visibility. Only ACTIVE notes are returned.
type PlatformNoteReader interface {
	// ListIndex returns the titles of notes whose audience contains audience
	// (empty audience: any) and, when tags is not empty, whose tags overlap.
	// Results are ordered by source key.
	ListIndex(ctx context.Context, audience string, tags []string) ([]memory.NoteRef, error)
	// Get returns nil, nil when the note does not exist or is archived.
	Get(ctx context.Context, id string) (*memory.PlatformNote, error)
	// Search is full text over title and body, best match first.
	Search(ctx context.Context, text string, tags []string, limit int) ([]memory.NoteRef, error)
}

// PlatformNoteSeeder is the only writer of mem_plt_memories and is meant for the
// boot seeder alone; agents and use cases must not hold it.
type PlatformNoteSeeder interface {
	// WithSeedLock runs fn holding a database-wide lock so concurrent instances
	// do not race, and in one transaction (ctx passed to fn carries it). When
	// another instance holds the lock, fn is not run and acquired is false.
	WithSeedLock(ctx context.Context, fn func(ctx context.Context) error) (acquired bool, err error)
	// UpsertBySourceKey inserts or updates the note identified by SourceKey and
	// makes it ACTIVE: an archived note is restored, and a PROPOSED one (a
	// committed platform proposal) is promoted, keeping its evidence. changed
	// is false when the stored content already matched and it was ACTIVE.
	UpsertBySourceKey(ctx context.Context, note memory.PlatformNote) (changed bool, err error)
	// ArchiveMissing archives every ACTIVE note whose source key is not in
	// keepKeys and returns how many it archived. PROPOSED notes are left for
	// review.
	ArchiveMissing(ctx context.Context, keepKeys []string) (archived int, err error)
}
