package getavatar

import (
	"context"
	"fmt"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.AgentID == "" {
		return Response{}, fmt.Errorf("agent id is required")
	}
	objectID, err := uc.pointer.GetAgentAvatarObjectID(ctx, uc.currentOrg.ID(), cmd.AgentID)
	if err != nil {
		return Response{}, fmt.Errorf("read agent avatar pointer: %w", err)
	}
	if objectID == "" {
		return Response{HasAvatar: false}, nil
	}
	url, err := uc.objects.SignedURL(ctx, objectID)
	if err != nil {
		return Response{}, fmt.Errorf("sign agent avatar url: %w", err)
	}
	return Response{HasAvatar: true, SignedURL: url}, nil
}
