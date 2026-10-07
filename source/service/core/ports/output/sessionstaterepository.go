package output

import (
	"context"
	"time"

	"naokiagents/service/core/domain/ticket"
)

// SessionStateRepository persists lease and thread metadata for INTERACTIVE tickets.
type SessionStateRepository interface {
	Ensure(ctx context.Context, ticketID, chatThreadID string) error
	GetByTicketID(ctx context.Context, ticketID string) (*ticket.SessionState, error)
	AcquireSendLease(ctx context.Context, ticketID, accountID, leaseID string, timeout time.Duration) (ticket.SessionLeaseAcquireResult, error)
	TouchSendLease(ctx context.Context, ticketID, leaseID string) error
	ReleaseSendLease(ctx context.Context, ticketID, leaseID string) error
	IncrementTurnCount(ctx context.Context, ticketID string) error
	SetThreadIDs(ctx context.Context, ticketID, chatThreadID string) error
	// SwitchChatThread points the session at toThreadID only while it still
	// points at fromThreadID and the caller holds the send lease leaseID (a
	// rewind). It reports false, writing nothing, when either has changed.
	SwitchChatThread(ctx context.Context, ticketID, fromThreadID, toThreadID, leaseID string) (bool, error)

	EnqueueInbound(ctx context.Context, in ticket.SessionInboundEnqueue) (*ticket.SessionInbound, error)
	GetInboundByID(ctx context.Context, inboundID string) (*ticket.SessionInbound, error)
	ClaimInboundPending(ctx context.Context, ticketID string, delivery ticket.SessionInboundDelivery) ([]ticket.SessionInbound, error)
	// ClaimAllInboundPending consumes every pending inbound row (any delivery), oldest first.
	// Used on turn DONE so next_iteration leftovers cannot strand after FinishStop.
	ClaimAllInboundPending(ctx context.Context, ticketID string) ([]ticket.SessionInbound, error)
	ListInboundPending(ctx context.Context, ticketID string) ([]ticket.SessionInbound, error)
	// SetPendingInboundDelivery updates delivery for all pending rows (pressure / relax).
	SetPendingInboundDelivery(ctx context.Context, ticketID string, delivery ticket.SessionInboundDelivery) (int, error)
	// UpdateInboundPending patches a pending row. attachmentIDs nil leaves attachment_ids unchanged.
	UpdateInboundPending(ctx context.Context, inboundID, content string, attachmentIDs *[]string) (*ticket.SessionInbound, error)
	CancelInboundPending(ctx context.Context, inboundID string) error
	// ListCancelledInboundMessageIDs returns thr_messages ids linked to cancelled inbound rows.
	ListCancelledInboundMessageIDs(ctx context.Context, ticketID string) ([]string, error)
	// ListPendingInboundMessageIDs returns thr_messages ids still waiting in the inbound queue.
	// Those rows must stay out of the painted thread until ClaimInboundPending (consume).
	ListPendingInboundMessageIDs(ctx context.Context, ticketID string) ([]string, error)
}
