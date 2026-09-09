package output

import (
	"context"
	"time"

	"naokiagents/service/core/domain/ticket"
)

type TicketRepository interface {
	Create(ctx context.Context, t ticket.Ticket) (string, error)
	GetByID(ctx context.Context, id string) (*ticket.Ticket, error)
	Update(ctx context.Context, t ticket.Ticket) error
	Delete(ctx context.Context, id string) error
	ListByTracker(ctx context.Context, ticketTrackerID string, offset, limit int) ([]ticket.Ticket, int, error)
	ListByProjectAndStatuses(ctx context.Context, projectID string, statuses []ticket.Status) ([]ticket.Ticket, error)
	ListByProjectAndKind(ctx context.Context, projectID string, kind ticket.Kind, offset, limit int) ([]ticket.Ticket, int, error)

	// Labels
	AddLabel(ctx context.Context, ticketID, label string) error
	RemoveLabel(ctx context.Context, ticketID, label string) error
	ListLabels(ctx context.Context, ticketID string, offset, limit int) ([]ticket.Label, int, error)

	// Relations
	AddRelation(ctx context.Context, r ticket.Relation) (string, error)
	// LinkChildren creates one CHILD_OF relation per child id in a single
	// transaction, used by the DECOMPOSITION worker to atomically link
	// all children produced by one decomposition run.
	LinkChildren(ctx context.Context, parentID string, childIDs []string) error
	GetRelationByID(ctx context.Context, id string) (*ticket.Relation, error)
	RemoveRelation(ctx context.Context, id string) error
	ListRelations(ctx context.Context, ticketID string, offset, limit int) ([]ticket.Relation, int, error)
	ListChildren(ctx context.Context, parentID string) ([]ticket.Relation, error)
	ListBlockers(ctx context.Context, ticketID string) ([]ticket.Relation, error)
	ListBlockedBy(ctx context.Context, ticketID string) ([]ticket.Relation, error)

	// Threads
	CreateThread(ctx context.Context, t ticket.Thread) (string, error)
	GetThreadByID(ctx context.Context, id string) (*ticket.Thread, error)
	ListThreads(ctx context.Context, ticketID string, offset, limit int) ([]ticket.Thread, int, error)
	DeleteThread(ctx context.Context, id string) error
	// UpdateThread persists a thread's mutable fields (name, assigned agent).
	UpdateThread(ctx context.Context, t ticket.Thread) error
	// Thread member (person) assignees, mirroring ticket members.
	AddThreadMember(ctx context.Context, threadID, accountID string) error
	RemoveThreadMember(ctx context.Context, threadID, accountID string) error
	ListThreadMemberAccountIDs(ctx context.Context, threadID string) ([]string, error)

	// Messages
	CreateMessage(ctx context.Context, m ticket.Message) (id string, createdAt time.Time, err error)
	// UpdateMessageContent rewrites thr_messages.message for any author (SYSTEM job parent seal).
	UpdateMessageContent(ctx context.Context, messageID, content string) error
	// UpdateUserMessageContent updates prose for a USER message (pending inbound edit).
	UpdateUserMessageContent(ctx context.Context, messageID, content string) error
	// DeleteUserMessage removes a USER prose row (pending inbound retract). Attachments cascade.
	DeleteUserMessage(ctx context.Context, messageID string) error
	// PublishMessages sets published_at (agent reading order) without rewriting created_at.
	PublishMessages(ctx context.Context, messageIDs []string, at time.Time) error
	GetMessageByID(ctx context.Context, id string) (*ticket.Message, error)
	ListMessages(ctx context.Context, threadID string, offset, limit int) ([]ticket.Message, int, error)
	CountByOrganization(ctx context.Context, organizationID string) (int64, error)
}
