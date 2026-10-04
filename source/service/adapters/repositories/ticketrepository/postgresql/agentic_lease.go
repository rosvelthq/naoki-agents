package postgresql

import (
	"context"
	"errors"
	"fmt"
	"time"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/services/conversations"
)

func (r *Repository) AcquireAgenticSendLease(
	ctx context.Context,
	threadID string,
	accountID string,
	leaseID string,
	timeout time.Duration,
) (ticket.AgenticLeaseAcquireResult, error) {
	if r.conversations == nil {
		return "", fmt.Errorf("acquire agentic lease: conversations service is required")
	}
	_, err := r.conversations.AcquireLease(ctx, conversations.AcquireLease{
		OrganizationID: r.org.ID(), ThreadID: threadID, Kind: conversations.LeaseAgentic,
		AccountID: accountID, LeaseID: leaseID, Timeout: timeout,
	})
	switch {
	case err == nil:
		return ticket.AgenticLeaseAcquired, nil
	case errors.Is(err, conversations.ErrLeaseBusy):
		return ticket.AgenticLeaseBusy, nil
	case errors.Is(err, conversations.ErrNotFound):
		return ticket.AgenticLeaseNotFound, nil
	default:
		return "", fmt.Errorf("acquire agentic lease: %w", err)
	}
}

// TouchAgenticSendLease is the heartbeat of a long agentic turn. It needs only
// the lease id, so it works from any replica.
func (r *Repository) TouchAgenticSendLease(ctx context.Context, threadID, leaseID string) error {
	err := r.conversations.TouchLease(ctx, conversations.TouchLease{
		OrganizationID: r.org.ID(), ThreadID: threadID, Kind: conversations.LeaseAgentic, LeaseID: leaseID,
	})
	if err != nil {
		return fmt.Errorf("touch agentic lease: %w", err)
	}
	return nil
}

func (r *Repository) ReleaseAgenticSendLease(ctx context.Context, threadID, leaseID string) error {
	err := r.conversations.ReleaseLease(ctx, conversations.ReleaseLease{
		OrganizationID: r.org.ID(), ThreadID: threadID, Kind: conversations.LeaseAgentic, LeaseID: leaseID,
	})
	if err != nil {
		return fmt.Errorf("release agentic lease: %w", err)
	}
	return nil
}
