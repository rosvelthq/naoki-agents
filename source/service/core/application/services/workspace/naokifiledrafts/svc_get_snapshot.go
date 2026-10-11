package naokifiledrafts

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
)

func (s *service) GetSnapshot(ctx context.Context, request interfaces.NaokifileGetSnapshotRequest) (interfaces.NaokifileSnapshot, error) {
	if err := validateScope(request.Scope); err != nil {
		return interfaces.NaokifileSnapshot{}, err
	}
	head, err := s.heads.Get(ctx, request.Scope.OrganizationID, request.Scope.ProjectID, request.Scope.RepositoryID)
	if err != nil {
		return interfaces.NaokifileSnapshot{}, fmt.Errorf("get naokifile head: %w", err)
	}
	if head == nil || head.HeadRevisionID == "" {
		return interfaces.NaokifileSnapshot{Head: head}, nil
	}
	revision, err := s.revisions.Get(ctx, request.Scope.OrganizationID, request.Scope.ProjectID, request.Scope.RepositoryID, head.HeadRevisionID)
	if err != nil {
		return interfaces.NaokifileSnapshot{}, fmt.Errorf("get naokifile revision: %w", err)
	}
	return interfaces.NaokifileSnapshot{Head: head, Revision: revision}, nil
}

func validateScope(scope interfaces.NaokifileScope) error {
	if scope.OrganizationID == "" || scope.ProjectID == "" || scope.RepositoryID == "" {
		return ErrInvalidRequest
	}
	return nil
}
