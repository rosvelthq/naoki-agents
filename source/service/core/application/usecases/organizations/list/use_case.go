package listorganizations

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgs output.OrganizationRepository
}

func NewUseCase(orgs output.OrganizationRepository) *UseCase {
	return &UseCase{orgs: orgs}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.AccountID == "" {
		return Response{}, fmt.Errorf("account id is required")
	}
	items, err := h.orgs.ListByAccount(ctx, cmd.AccountID)
	if err != nil {
		return Response{}, fmt.Errorf("list organizations: %w", err)
	}
	return Response{Items: items}, nil
}
