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
// keyed by agent ID. Avatar pointers are resolved in a single batch lookup to
// avoid an N+1 across agents; only signing runs per agent. It is best-effort:
// when storage is disabled (a noop image service), an agent has no avatar, or
// the pointer/sign step fails, that agent is simply omitted from the map rather
// than failing the whole list.
func (u *UseCase) resolveAvatarURLs(ctx context.Context, agents []organization.Agent) map[string]string {
	orgID := u.currentOrg.ID()
	agentIDs := make([]string, len(agents))
	for i, a := range agents {
		agentIDs[i] = a.ID
	}
	objectIDs, err := u.avatars.GetAgentAvatarObjectIDs(ctx, orgID, agentIDs)
	if err != nil {
		return nil
	}
	urls := make(map[string]string, len(objectIDs))
	for _, a := range agents {
		objectID := objectIDs[a.ID]
		if objectID == "" {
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
