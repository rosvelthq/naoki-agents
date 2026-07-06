package get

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
		return Response{HasAvatar: false}, nil
	}
	url, err := uc.objects.SignedURL(ctx, objectID)
	if err != nil {
		return Response{}, fmt.Errorf("sign avatar url: %w", err)
	}
	return Response{HasAvatar: true, SignedURL: url}, nil
}
