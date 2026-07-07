package removelogo

import (
	"context"
	"fmt"
)

func (uc *UseCase) Execute(ctx context.Context, _ Command) (Response, error) {
	orgID := uc.currentOrg.ID()
	objectID, err := uc.pointer.GetLogoObjectID(ctx, orgID)
	if err != nil {
		return Response{}, fmt.Errorf("read logo pointer: %w", err)
	}
	if objectID == "" {
		return Response{}, nil
	}
	if err := uc.pointer.SetLogoObjectID(ctx, orgID, nil); err != nil {
		return Response{}, fmt.Errorf("clear logo pointer: %w", err)
	}
	if err := uc.objects.Remove(ctx, objectID); err != nil {
		return Response{}, fmt.Errorf("remove logo object: %w", err)
	}
	return Response{}, nil
}
