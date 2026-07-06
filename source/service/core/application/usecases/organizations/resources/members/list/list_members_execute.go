package list

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/organization"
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
	return Response{Members: members, AvatarSignedURLs: uc.resolveAvatarURLs(ctx, members)}, nil
}

// resolveAvatarURLs embeds a short-lived signed URL per member avatar (D-27),
// keyed by member ID. Avatar pointers are resolved in a single batch lookup to
// avoid an N+1 across members; only signing runs per member. It is best-effort:
// when storage is disabled, a member has no avatar, or the pointer/sign step
// fails, that member is simply omitted from the map rather than failing the
// whole list.
func (uc *UseCase) resolveAvatarURLs(ctx context.Context, members []organization.Member) map[string]string {
	if uc.images == nil || uc.avatars == nil {
		return nil
	}
	accountIDs := make([]string, len(members))
	for i, m := range members {
		accountIDs[i] = m.AccountID
	}
	objectIDs, err := uc.avatars.GetAccountAvatarObjectIDs(ctx, accountIDs)
	if err != nil {
		return nil
	}
	urls := make(map[string]string, len(objectIDs))
	for _, m := range members {
		objectID := objectIDs[m.AccountID]
		if objectID == "" {
			continue
		}
		url, err := uc.images.SignedURL(ctx, objectID)
		if err != nil {
			continue
		}
		urls[m.ID] = url
	}
	return urls
}
