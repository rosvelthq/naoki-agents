package output

import (
	"context"
	"errors"
	"time"

	"naokiagents/service/core/domain/naokifile"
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
// Each row also carries workspace lifecycle status (UNCONFIGURED → RUNNABLE)
// so clients can show progress from link time even before content exists.
//
// Spec: .context/plan/IP-184/07-virtual-naokifile-and-per-repo-eval.md
type NaokifileRepository interface {
	// GetByRepoID returns the virtual NAOKIFILE for repoID when persisted
	// content exists, or [ErrNaokifileNotFound] when none is stored. Placeholder
	// rows (status-only, null content) are not returned here.
	GetByRepoID(ctx context.Context, repoID string) (VirtualNaokifile, error)

	// Upsert stores or replaces the virtual NAOKIFILE for repoID. The
	// repository does not validate the content; callers must invoke
	// naokifile.Validate before persisting.
	Upsert(ctx context.Context, repoID string, content []byte) (VirtualNaokifile, error)

	// EnsureUnconfigured inserts or resets a placeholder row for repoID inside
	// the same transaction as repository link creation.
	EnsureUnconfigured(ctx context.Context, repoID string) error

	// SetWorkspaceStatus updates lifecycle fields for repoID.
	SetWorkspaceStatus(ctx context.Context, repoID string, status naokifile.WorkspaceStatus, lastError string, markEvaluated bool) error

	// GetWorkspace returns lifecycle metadata for repoID, or
	// [ErrNaokifileWorkspaceNotFound] when no row exists.
	GetWorkspace(ctx context.Context, repoID string) (NaokifileWorkspace, error)

	// ListWorkspacesByRepoIDs returns workspace rows for the given repositories.
	ListWorkspacesByRepoIDs(ctx context.Context, repoIDs []string) (map[string]NaokifileWorkspace, error)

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

// NaokifileWorkspace is lifecycle metadata for a repository's NAOKIFILE.
type NaokifileWorkspace struct {
	RepoID      string
	Status      naokifile.WorkspaceStatus
	LastError   string
	EvaluatedAt *time.Time
	UpdatedAt   time.Time
}

// ErrNaokifileNotFound is returned by [NaokifileRepository.GetByRepoID]
// when no virtual record exists for the given repository.
var ErrNaokifileNotFound = errors.New("naokifile not found")

// ErrNaokifileWorkspaceNotFound is returned when no workspace row exists.
var ErrNaokifileWorkspaceNotFound = errors.New("naokifile workspace not found")
