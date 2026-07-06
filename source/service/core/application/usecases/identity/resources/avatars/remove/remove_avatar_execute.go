package remove

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/storageobject"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.AccountID == "" {
		return Response{}, fmt.Errorf("%w", storageobject.ErrMissingActor)
	}
	objectID, err := uc.pointer.GetAccountAvatarObjectID(ctx, cmd.AccountID)
	if err != nil {
		return Response{}, fmt.Errorf("read avatar pointer: %w", err)
	}
	if objectID == "" {
		return Response{}, nil
	}
	// Clear the pointer first so the object is unreferenced, then delete it.
	if err := uc.pointer.SetAccountAvatarObjectID(ctx, cmd.AccountID, nil); err != nil {
		return Response{}, fmt.Errorf("clear avatar pointer: %w", err)
	}
	if err := uc.objects.Remove(ctx, objectID); err != nil {
		return Response{}, fmt.Errorf("remove avatar object: %w", err)
	}
	return Response{}, nil
}
