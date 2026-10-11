package interfaces

import (
	"context"

	"naokiagents/service/core/domain/naokifile"
)

// NaokifileSource identifies a pinned source; it is never inferred from a repository alone.
type NaokifileSource struct {
	Kind        naokifile.SourceKind
	RevisionID  string
	Branch      string
	CommitSHA   string
	ContentHash string
}

// NaokifileSourceService resolves bytes only from an explicit revision or repository-blob pin.
type NaokifileSourceService interface {
	ResolvePinned(ctx context.Context, request NaokifileResolvePinnedRequest) (NaokifileResolvedSource, error)
	ReadRepoBlobSnapshot(ctx context.Context, request NaokifileReadRepoBlobSnapshotRequest) (NaokifileResolvedSource, error)
}

type NaokifileResolvePinnedRequest struct {
	Scope  NaokifileScope
	Source NaokifileSource
}

type NaokifileReadRepoBlobSnapshotRequest struct {
	Scope       NaokifileScope
	Branch      string
	CommitSHA   string
	ContentHash string
}

// NaokifileResolvedSource contains the exact bytes and immutable source identity used by an operation.
type NaokifileResolvedSource struct {
	Source   NaokifileSource
	Content  []byte
	Revision *naokifile.Revision
}
