package checkout

import (
	"context"
	"fmt"
)

const checkoutSessionCompleted = "checkout.session.completed"

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if err := cmd.CheckoutState.Validate(); err != nil {
		return Response{}, err
	}
	txCtx, tx, err := uc.txMgr.Begin(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	claimed, err := uc.events.Claim(txCtx, cmd.EventRID, checkoutSessionCompleted, cmd.OccurredAt)
	if err != nil {
		return Response{}, fmt.Errorf("claim webhook event: %w", err)
	}
	if !claimed {
		return Response{Processed: false}, nil
	}
	if err := uc.subs.ApplyCheckoutState(txCtx, cmd.CheckoutState); err != nil {
		return Response{}, err
	}
	if err := tx.Commit(); err != nil {
		return Response{}, fmt.Errorf("commit tx: %w", err)
	}
	return Response{Processed: true}, nil
}
