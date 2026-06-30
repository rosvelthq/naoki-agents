package list

import (
	"context"
	"fmt"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	members, err := uc.orgs.ListMembers(ctx, uc.currentOrg.ID())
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
