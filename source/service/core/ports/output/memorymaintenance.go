package output

import (
	"context"
	"time"

	"naokiagents/service/core/domain/memory"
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

// MemoryPromotion is maintenance-only as well: it reads lessons across
// organizations to propose platform notes. Never hand it to an agent or a use
// case. Proposals are written PROPOSED and no agent reads them; a person at
// Naoki approves one by committing it as a seed file.
type MemoryPromotion interface {
	// PromotionCandidates groups ACTIVE agent lessons titled title (helpful >= 2,
	// harmful = 0) by their sorted tag set and returns, best supported first,
	// at most limit groups that two or more organizations learned.
	PromotionCandidates(ctx context.Context, title string, limit int) ([]memory.PromotionCandidate, error)
	// ProposalBlocked reports whether a platform note already has sourceKey (in
	// any status) or an ACTIVE platform note has exactly the tag set tags.
	ProposalBlocked(ctx context.Context, sourceKey string, tags []string) (bool, error)
	// InsertProposal stores note as a PROPOSED platform note with evidence.
	// inserted is false when its source key is already taken.
	InsertProposal(ctx context.Context, note memory.PlatformNote, evidence memory.PromotionEvidence) (inserted bool, err error)
	// ListProposals returns every PROPOSED platform note, oldest first.
	ListProposals(ctx context.Context) ([]memory.PlatformProposal, error)
}
