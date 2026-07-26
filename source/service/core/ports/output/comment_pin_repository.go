package output

import (
	"context"
	"time"

	"naokiagents/service/core/domain/commentpin"
)

// CommentPinRepository persists element-anchored preview comment pins and their
// messages. Kept separate from TicketRepository so ticket-only fakes needn't
// implement it.
type CommentPinRepository interface {
	// CreateCommentPin inserts the pin plus any p.Messages atomically.
	CreateCommentPin(ctx context.Context, p commentpin.Pin) (id string, createdAt time.Time, err error)
	GetCommentPinByID(ctx context.Context, id string) (*commentpin.Pin, error)
	// ListCommentPins returns pins with their Messages populated (oldest first).
	ListCommentPins(ctx context.Context, ticketID string, offset, limit int) ([]commentpin.Pin, int, error)
	SetCommentPinResolved(ctx context.Context, id string, resolved bool) error
	DeleteCommentPin(ctx context.Context, id string) error
	CreateCommentPinMessage(ctx context.Context, m commentpin.Message) (id string, createdAt time.Time, err error)
}
