package naokifilesource

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
)

func (s *service) ReadRepoBlobSnapshot(ctx context.Context, request interfaces.NaokifileReadRepoBlobSnapshotRequest) (interfaces.NaokifileResolvedSource, error) {
	if err := validateScope(request.Scope); err != nil || request.Branch == "" || request.CommitSHA == "" || request.ContentHash == "" {
		return interfaces.NaokifileResolvedSource{}, ErrInvalidSource
	}
	repo, err := s.repos.GetByID(ctx, request.Scope.RepositoryID)
	if err != nil {
		return interfaces.NaokifileResolvedSource{}, fmt.Errorf("get repository: %w", err)
	}
	if repo == nil {
		return interfaces.NaokifileResolvedSource{}, ErrInvalidSource
	}
	blob, err := s.blobs.Get(ctx, *repo)
	if err != nil {
		return interfaces.NaokifileResolvedSource{}, fmt.Errorf("read repo blob: %w", err)
	}
	if blob == nil || blob.Branch != request.Branch || blob.CommitSHA != request.CommitSHA || blob.ContentHash != request.ContentHash {
		return interfaces.NaokifileResolvedSource{}, ErrSourceChanged
	}
	return interfaces.NaokifileResolvedSource{
		Source: interfaces.NaokifileSource{
			Kind:        naokifile.SourceKindRepoBlob,
			Branch:      blob.Branch,
			CommitSHA:   blob.CommitSHA,
			ContentHash: blob.ContentHash,
		},
		Content: append([]byte(nil), blob.Content...),
	}, nil
}
