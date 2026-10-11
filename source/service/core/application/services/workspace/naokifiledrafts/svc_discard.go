package naokifiledrafts

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
)

func (s *service) Discard(ctx context.Context, request interfaces.NaokifileDiscardDraftRequest) (interfaces.NaokifileSnapshot, error) {
	if err := validateScope(request.Scope); err != nil {
		return interfaces.NaokifileSnapshot{}, err
	}
	head, err := s.heads.Clear(ctx, request.Scope.OrganizationID, request.Scope.ProjectID, request.Scope.RepositoryID, request.ExpectedHeadVersion)
	if err != nil {
		return interfaces.NaokifileSnapshot{}, fmt.Errorf("clear naokifile head: %w", err)
	}
	return interfaces.NaokifileSnapshot{Head: head}, nil
}
