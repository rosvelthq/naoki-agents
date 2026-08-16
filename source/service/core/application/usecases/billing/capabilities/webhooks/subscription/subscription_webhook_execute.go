package subscription

import (
	"context"
	"fmt"
	"strings"

	billingcommand "naokiagents/service/core/application/errors/billingcommand"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if err := cmd.ProviderSubscriptionState.Validate(); err != nil {
		return Response{}, err
	}
	eventType := strings.TrimSpace(cmd.EventType)
	switch eventType {
	case "customer.subscription.created", "customer.subscription.updated", "customer.subscription.deleted":
	default:
		return Response{}, billingcommand.ErrUnsupportedWebhookEvent
	}
	txCtx, tx, err := uc.txMgr.Begin(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	claimed, err := uc.events.Claim(txCtx, cmd.EventRID, eventType, cmd.OccurredAt)
	if err != nil {
		return Response{}, fmt.Errorf("claim webhook event: %w", err)
	}
	if !claimed {
		return Response{Processed: false}, nil
	}
	if err := uc.subs.ApplyProviderState(txCtx, cmd.ProviderSubscriptionState); err != nil {
		return Response{}, err
	}
	if err := tx.Commit(); err != nil {
		return Response{}, fmt.Errorf("commit tx: %w", err)
	}
	return Response{Processed: true}, nil
}
