package get

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/billing"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	orgID := u.org.ID()
	if orgID == "" {
		return Response{}, fmt.Errorf("organization id is required")
	}
	sub, err := u.subs.GetByOrganization(ctx, orgID)
	if err != nil {
		return Response{}, fmt.Errorf("get subscription: %w", err)
	}
	if sub == nil {
		return Response{}, billing.ErrSubscriptionMissing
	}
	return Response{Subscription: *sub}, nil
}
