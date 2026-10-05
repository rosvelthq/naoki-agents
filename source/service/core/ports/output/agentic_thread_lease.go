package output

import (
	"context"
	"time"

	"naokiagents/service/core/domain/ticket"
)

// AgenticThreadLeaseRepository serializes mention-triggered agentic turns
// per thread (one in-flight turn at a time).
type AgenticThreadLeaseRepository interface {
	AcquireAgenticSendLease(ctx context.Context, threadID, accountID, leaseID string, timeout time.Duration) (ticket.AgenticLeaseAcquireResult, error)
	TouchAgenticSendLease(ctx context.Context, threadID, leaseID string) error
	ReleaseAgenticSendLease(ctx context.Context, threadID, leaseID string) error
}
