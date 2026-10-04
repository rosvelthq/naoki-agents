package postgresql

import (
	"context"
	"errors"
	"fmt"
	"time"

	"naokiagents/service/adapters/repositories/conversationsbridge"
	"naokiagents/service/core/domain/chat"
	"naokiagents/services/conversations"
)

func (r *Repository) AcquireSendLease(
	ctx context.Context,
	conversationID string,
	accountID string,
	leaseID string,
	timeout time.Duration,
) (chat.LeaseAcquireResult, error) {
	_, err := r.conversations.AcquireLease(ctx, conversations.AcquireLease{
		OrganizationID: r.org.ID(), ThreadID: conversationID, Kind: conversations.LeaseSend,
		AccountID: accountID, LeaseID: leaseID, Timeout: timeout,
	})
	switch {
	case err == nil:
		return chat.LeaseAcquired, nil
	case errors.Is(err, conversations.ErrLeaseBusy):
		return chat.LeaseBusy, nil
	case errors.Is(err, conversations.ErrNotFound):
		return chat.LeaseNotFound, nil
	default:
		return "", fmt.Errorf("acquire assistant lease: %w", mapConversationError(err))
	}
}

func (r *Repository) ReleaseSendLease(ctx context.Context, conversationID, leaseID string, markInterrupted bool) error {
	if err := r.conversations.ReleaseLease(ctx, conversations.ReleaseLease{
		OrganizationID: r.org.ID(), ThreadID: conversationID, Kind: conversations.LeaseSend, LeaseID: leaseID,
	}); err != nil {
		return fmt.Errorf("release assistant lease: %w", mapConversationError(err))
	}
	if !markInterrupted {
		return nil
	}
	state, err := r.conversations.ThreadState(ctx, conversations.GetThread{
		OrganizationID: r.org.ID(), ThreadID: conversationID,
	})
	if err != nil {
		return fmt.Errorf("append assistant interruption thread state: %w", mapConversationError(err))
	}
	payload, err := conversations.NewPayload(conversations.EventView{
		Kind: conversations.EventTurnEnded, Status: conversations.TurnInterrupted, StopReason: "legacy_release",
	}, nil)
	if err != nil {
		return err
	}
	_, err = r.conversations.Append(ctx, conversations.Append{
		OrganizationID: r.org.ID(), ThreadID: conversationID,
		Messages: []conversations.NewMessage{{
			Type: conversations.TypeEvent, TurnID: conversationsbridge.TurnID(nil, state.OpenTurnID), Payload: payload,
		}},
	})
	if err != nil {
		return fmt.Errorf("append assistant interruption: %w", mapConversationError(err))
	}
	return nil
}
