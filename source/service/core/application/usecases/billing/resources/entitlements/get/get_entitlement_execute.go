package get

import (
	"context"
	"fmt"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	orgID := u.org.ID()
	if orgID == "" {
		return Response{}, fmt.Errorf("organization id is required")
	}
	snap, err := u.entitlements.Snapshot(ctx, orgID)
	if err != nil {
		return Response{}, err
	}
	return Response{Snapshot: snap}, nil
}
