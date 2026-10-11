package naokifiledrafts

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
)

func (s *service) Propose(ctx context.Context, request interfaces.NaokifileProposeRequest) (naokifile.Revision, error) {
	if err := validateScope(request.Scope); err != nil || len(request.Content) == 0 {
		return naokifile.Revision{}, ErrInvalidRequest
	}
	source := request.SourceKind
	if source == "" {
		source = naokifile.SourceKindAIProposal
	}
	if source != naokifile.SourceKindAIProposal && source != naokifile.SourceKindTicketProposal {
		return naokifile.Revision{}, ErrInvalidRequest
	}
	if !request.AuthorKind.IsValid() || request.AuthorID == "" || request.IdempotencyKey == "" {
		return naokifile.Revision{}, ErrInvalidRequest
	}
	parsed, err := s.parser.Parse(ctx, request.Content)
	if err != nil {
		return naokifile.Revision{}, fmt.Errorf("parse naokifile: %w", err)
	}
	if err := naokifile.Validate(parsed.Naokifile); err != nil {
		return naokifile.Revision{}, fmt.Errorf("validate naokifile: %w", err)
	}
	normalized := parsed.NormalizedBytes
	if len(normalized) == 0 {
		normalized = append([]byte(nil), request.Content...)
	}
	created, err := s.revisions.Create(ctx, naokifile.Revision{
		OrganizationID:    request.Scope.OrganizationID,
		ProjectID:         request.Scope.ProjectID,
		RepositoryID:      request.Scope.RepositoryID,
		SourceKind:        source,
		AuthoredContent:   append([]byte(nil), request.Content...),
		NormalizedContent: append([]byte(nil), normalized...),
		DocumentHash:      hash(normalized),
		ImageFingerprint:  naokifile.Fingerprint(parsed.Naokifile),
		ParentRevisionID:  request.ParentRevisionID,
		BaseBranch:        request.BaseBranch,
		BaseCommitSHA:     request.BaseCommitSHA,
		AuthorKind:        request.AuthorKind,
		AuthorID:          request.AuthorID,
		IdempotencyKey:    request.IdempotencyKey,
		ProposalState:     naokifile.ProposalStateProposed,
		CreatedAt:         time.Now().UTC(),
	})
	if err != nil {
		return naokifile.Revision{}, fmt.Errorf("create proposal revision: %w", err)
	}
	return *created, nil
}
