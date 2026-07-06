package getlogo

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
		return Response{HasLogo: false}, nil
	}
	url, err := uc.objects.SignedURL(ctx, objectID)
	if err != nil {
		return Response{}, fmt.Errorf("sign logo url: %w", err)
	}
	return Response{HasLogo: true, SignedURL: url}, nil
}
