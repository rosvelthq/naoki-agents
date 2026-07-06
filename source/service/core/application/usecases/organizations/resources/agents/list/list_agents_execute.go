package list

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/organization"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	items, err := u.agents.ListByOrganization(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("list agents: %w", err)
	}
	return Response{Agents: items, AvatarSignedURLs: u.resolveAvatarURLs(ctx, items)}, nil
}

// resolveAvatarURLs embeds a short-lived signed URL per agent avatar (D-27),
// keyed by agent ID. It is best-effort: when storage is disabled, an agent has
// no avatar, or the pointer/sign step fails, that agent is simply omitted from
// the map rather than failing the whole list.
func (u *UseCase) resolveAvatarURLs(ctx context.Context, agents []organization.Agent) map[string]string {
	if u.images == nil || u.avatars == nil {
		return nil
	}
	orgID := u.currentOrg.ID()
	urls := make(map[string]string, len(agents))
	for _, a := range agents {
		objectID, err := u.avatars.GetAgentAvatarObjectID(ctx, orgID, a.ID)
		if err != nil || objectID == "" {
			continue
		}
		url, err := u.images.SignedURL(ctx, objectID)
		if err != nil {
			continue
		}
		urls[a.ID] = url
	}
	return urls
}
