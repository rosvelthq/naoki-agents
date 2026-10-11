package naokifiledrafts

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
)

func (s *service) Save(ctx context.Context, request interfaces.NaokifileSaveDraftRequest) (interfaces.NaokifileSnapshot, error) {
	return s.save(ctx, request, naokifile.SourceKindDraft)
}

func (s *service) save(ctx context.Context, request interfaces.NaokifileSaveDraftRequest, sourceKind naokifile.SourceKind) (interfaces.NaokifileSnapshot, error) {
	if err := validateScope(request.Scope); err != nil || len(request.Content) == 0 {
		return interfaces.NaokifileSnapshot{}, ErrInvalidRequest
	}
	if !request.AuthorKind.IsValid() || request.AuthorID == "" {
		return interfaces.NaokifileSnapshot{}, ErrInvalidRequest
	}
	parsed, err := s.parser.Parse(ctx, request.Content)
	if err != nil {
		return interfaces.NaokifileSnapshot{}, fmt.Errorf("parse naokifile: %w", err)
	}
	if err := naokifile.Validate(parsed.Naokifile); err != nil {
		return interfaces.NaokifileSnapshot{}, fmt.Errorf("validate naokifile: %w", err)
	}
	normalized := parsed.NormalizedBytes
	if len(normalized) == 0 {
		normalized = append([]byte(nil), request.Content...)
	}
	created, err := s.revisions.Create(ctx, naokifile.Revision{
		OrganizationID:    request.Scope.OrganizationID,
		ProjectID:         request.Scope.ProjectID,
		RepositoryID:      request.Scope.RepositoryID,
		SourceKind:        sourceKind,
		AuthoredContent:   append([]byte(nil), request.Content...),
		NormalizedContent: append([]byte(nil), normalized...),
		DocumentHash:      hash(normalized),
		ImageFingerprint:  naokifile.Fingerprint(parsed.Naokifile),
		BaseBranch:        request.BaseBranch,
		BaseCommitSHA:     request.BaseCommitSHA,
		AuthorKind:        request.AuthorKind,
		AuthorID:          request.AuthorID,
		IdempotencyKey:    request.IdempotencyKey,
		ProposalState:     naokifile.ProposalStateNone,
		CreatedAt:         time.Now().UTC(),
	})
	if err != nil {
		return interfaces.NaokifileSnapshot{}, fmt.Errorf("create naokifile revision: %w", err)
	}
	head, err := s.heads.Set(ctx, naokifile.Head{
		OrganizationID: request.Scope.OrganizationID,
		ProjectID:      request.Scope.ProjectID,
		RepositoryID:   request.Scope.RepositoryID,
		HeadRevisionID: created.ID,
		SourceKind:     sourceKind,
	}, request.ExpectedHeadVersion)
	if err != nil {
		return interfaces.NaokifileSnapshot{}, fmt.Errorf("set naokifile head: %w", err)
	}
	return interfaces.NaokifileSnapshot{Head: head, Revision: created}, nil
}

func hash(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}
