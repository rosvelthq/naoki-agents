package naokifilesource

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
)

func (s *service) ResolvePinned(ctx context.Context, request interfaces.NaokifileResolvePinnedRequest) (interfaces.NaokifileResolvedSource, error) {
	if err := validateScope(request.Scope); err != nil || !request.Source.Kind.IsValid() {
		return interfaces.NaokifileResolvedSource{}, ErrInvalidSource
	}
	switch request.Source.Kind {
	case naokifile.SourceKindDraft, naokifile.SourceKindAIProposal, naokifile.SourceKindTicketProposal:
		if request.Source.RevisionID == "" {
			return interfaces.NaokifileResolvedSource{}, ErrInvalidSource
		}
		revision, err := s.revisions.Get(ctx, request.Scope.OrganizationID, request.Scope.ProjectID, request.Scope.RepositoryID, request.Source.RevisionID)
		if err != nil {
			return interfaces.NaokifileResolvedSource{}, fmt.Errorf("get pinned revision: %w", err)
		}
		if revision == nil || revision.SourceKind != request.Source.Kind {
			return interfaces.NaokifileResolvedSource{}, ErrInvalidSource
		}
		return interfaces.NaokifileResolvedSource{
			Source:   request.Source,
			Content:  append([]byte(nil), revision.NormalizedContent...),
			Revision: revision,
		}, nil
	case naokifile.SourceKindRepoBlob:
		return s.ReadRepoBlobSnapshot(ctx, interfaces.NaokifileReadRepoBlobSnapshotRequest{
			Scope:       request.Scope,
			Branch:      request.Source.Branch,
			CommitSHA:   request.Source.CommitSHA,
			ContentHash: request.Source.ContentHash,
		})
	default:
		return interfaces.NaokifileResolvedSource{}, ErrInvalidSource
	}
}

func validateScope(scope interfaces.NaokifileScope) error {
	if scope.OrganizationID == "" || scope.ProjectID == "" || scope.RepositoryID == "" {
		return ErrInvalidSource
	}
	return nil
}
