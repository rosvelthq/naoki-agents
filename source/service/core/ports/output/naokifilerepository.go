package output

import (
	"context"
	"errors"
	"time"
)

// NaokifileRepository persists "virtual" NAOKIFILEs — drafts or overrides
// not yet committed to a repository. The bytes stored are the raw,
// user-authored YAML, NOT the normalized form: normalization happens at
// every parse, so changing the canonicalizer never invalidates stored
// records.
//
// Identity is per-repository: one row per [vcs.Repository.ID]. When the
// repo blob takes precedence, the row is marked superseded (not deleted)
// so the UI can prompt cleanup.
//
// Spec: .context/plan/IP-184/07-virtual-naokifile-and-per-repo-eval.md
type NaokifileRepository interface {
	// GetByRepoID returns the virtual NAOKIFILE for repoID, or
	// [ErrNaokifileNotFound] if none is stored. The raw bytes are
	// returned; the caller is responsible for parsing.
	GetByRepoID(ctx context.Context, repoID string) (VirtualNaokifile, error)

	// Upsert stores or replaces the virtual NAOKIFILE for repoID. The
	// repository does not validate the content; callers must invoke
	// naokifile.Validate before persisting.
	Upsert(ctx context.Context, repoID string, content []byte) (VirtualNaokifile, error)

	// MarkSuperseded flags the virtual record as overridden by a real
	// committed NAOKIFILE. Idempotent: calling it on an already-superseded
	// row is a no-op.
	MarkSuperseded(ctx context.Context, repoID string) error

	// Delete removes the virtual record outright. Used when the repo is
	// unlinked or the user explicitly discards the draft.
	Delete(ctx context.Context, repoID string) error
}

// VirtualNaokifile is the persisted draft form of a NAOKIFILE.
type VirtualNaokifile struct {
	RepoID    string
	Content   []byte
	UpdatedAt time.Time
	// SupersededAt is non-nil when a repo blob has taken over for this
	// repository. The row is kept (not deleted) so the UI can prompt the
	// user to discard or re-adopt the draft.
	SupersededAt *time.Time
}

// ErrNaokifileNotFound is returned by [NaokifileRepository.GetByRepoID]
// when no virtual record exists for the given repository.
var ErrNaokifileNotFound = errors.New("naokifile not found")
