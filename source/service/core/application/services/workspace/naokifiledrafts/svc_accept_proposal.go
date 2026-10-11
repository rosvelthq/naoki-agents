package naokifiledrafts

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
)

func (s *service) AcceptProposal(ctx context.Context, request interfaces.NaokifileProposalDecisionRequest) (interfaces.NaokifileSnapshot, error) {
	revision, err := s.proposal(ctx, request)
	if err != nil {
		return interfaces.NaokifileSnapshot{}, err
	}
	if revision.ProposalState != naokifile.ProposalStateProposed {
		return interfaces.NaokifileSnapshot{}, ErrInvalidRequest
	}
	if err := revision.DecideProposal(naokifile.ProposalStateAccepted, request.AccountID, time.Now().UTC()); err != nil {
		return interfaces.NaokifileSnapshot{}, fmt.Errorf("accept proposal: %w", err)
	}
	revision, err = s.revisions.Decide(ctx, *revision, naokifile.ProposalStateProposed)
	if err != nil {
		return interfaces.NaokifileSnapshot{}, fmt.Errorf("persist accepted proposal: %w", err)
	}
	head, err := s.heads.Set(ctx, naokifile.Head{
		OrganizationID: request.Scope.OrganizationID,
		ProjectID:      request.Scope.ProjectID,
		RepositoryID:   request.Scope.RepositoryID,
		HeadRevisionID: revision.ID,
		SourceKind:     revision.SourceKind,
	}, request.ExpectedHeadVersion)
	if err != nil {
		return interfaces.NaokifileSnapshot{}, fmt.Errorf("accept proposal head: %w", err)
	}
	return interfaces.NaokifileSnapshot{Head: head, Revision: revision}, nil
}

func (s *service) proposal(ctx context.Context, request interfaces.NaokifileProposalDecisionRequest) (*naokifile.Revision, error) {
	if err := validateScope(request.Scope); err != nil || request.RevisionID == "" || request.AccountID == "" {
		return nil, ErrInvalidRequest
	}
	revision, err := s.revisions.Get(ctx, request.Scope.OrganizationID, request.Scope.ProjectID, request.Scope.RepositoryID, request.RevisionID)
	if err != nil {
		return nil, fmt.Errorf("get proposal revision: %w", err)
	}
	if revision == nil {
		return nil, ErrInvalidRequest
	}
	return revision, nil
}
