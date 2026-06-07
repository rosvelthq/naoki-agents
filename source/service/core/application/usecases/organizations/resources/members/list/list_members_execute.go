package list

import (
	"context"
	"fmt"

	orgcommand "naokiagents/service/core/application/errors/orgcommand"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrOrganizationIDRequired)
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
