package removeavatar

import (
	"context"
	"fmt"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.AgentID == "" {
		return Response{}, fmt.Errorf("agent id is required")
	}
	orgID := uc.currentOrg.ID()
	objectID, err := uc.pointer.GetAgentAvatarObjectID(ctx, orgID, cmd.AgentID)
	if err != nil {
		return Response{}, fmt.Errorf("read agent avatar pointer: %w", err)
	}
	if objectID == "" {
		return Response{}, nil
	}
	if err := uc.pointer.SetAgentAvatarObjectID(ctx, orgID, cmd.AgentID, nil); err != nil {
		return Response{}, fmt.Errorf("clear agent avatar pointer: %w", err)
	}
	if err := uc.objects.Remove(ctx, objectID); err != nil {
		return Response{}, fmt.Errorf("remove agent avatar object: %w", err)
	}
	return Response{}, nil
}
