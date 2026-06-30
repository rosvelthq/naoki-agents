package get

import (
	"context"
	"fmt"

	domorganization "naokiagents/service/core/domain/organization"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	org, err := uc.orgs.GetByID(ctx, uc.currentOrg.ID())
	if err != nil {
		return Response{}, fmt.Errorf("get organization: %w", err)
	}
	if org == nil {
		return Response{}, fmt.Errorf("%w", domorganization.ErrOrganizationNotFound)
	}
	return Response{Organization: *org}, nil
}
