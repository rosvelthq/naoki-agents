package listorgmembers

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgs     output.OrganizationRepository
	accounts output.AccountRepository
}

func NewUseCase(orgs output.OrganizationRepository, accounts output.AccountRepository) *UseCase {
	return &UseCase{orgs: orgs, accounts: accounts}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" {
		return Response{}, fmt.Errorf("organization id is required")
	}
	members, err := uc.orgs.ListMembers(ctx, cmd.OrganizationID)
	if err != nil {
		return Response{}, fmt.Errorf("list members: %w", err)
	}
	accountIDs := make([]string, len(members))
	for i, m := range members {
		accountIDs[i] = m.AccountID
	}
	emails, err := uc.accounts.GetEmailsByAccountIDs(ctx, accountIDs)
	if err != nil {
		return Response{}, fmt.Errorf("get member emails: %w", err)
	}
	for i := range members {
		members[i].Email = emails[members[i].AccountID]
	}
	return Response{Members: members}, nil
}
