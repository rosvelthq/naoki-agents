package rewind

import (
	"context"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

// Conversations is the slice of the conversations service a rewind uses.
type Conversations interface {
	GetMessage(ctx context.Context, q conversations.GetMessage) (conversations.Message, error)
	List(ctx context.Context, q conversations.List) (conversations.Page, error)
	LatestEvents(ctx context.Context, q conversations.LatestEvents) (map[string]conversations.Message, error)
	Tail(ctx context.Context, q conversations.Tail) ([]conversations.Message, error)
	ThreadState(ctx context.Context, q conversations.GetThread) (conversations.ThreadState, error)
	Append(ctx context.Context, cmd conversations.Append) ([]conversations.Message, error)
	ForkThread(ctx context.Context, cmd conversations.ForkThread) (conversations.Thread, error)
	UpdateThread(ctx context.Context, cmd conversations.UpdateThread) (conversations.Thread, error)
}

type Options struct {
	// LeaseTimeout is the send lease's: a lease older than this belongs to a
	// dead turn and does not block the rewind.
	LeaseTimeout time.Duration
	// MaxMessages is the window searched for a pending ask, as send does.
	MaxMessages int
}

type UseCase struct {
	tickets       output.TicketRepository
	ticketMembers output.TicketMemberRepository
	sessionState  output.SessionStateRepository
	conversations Conversations
	restorer      interfaces.SessionCodeRestoreService
	leaseTimeout  time.Duration
	maxMessages   int
}

// NewUseCase takes the session's repositories and conversations; restorer is
// optional (nil rewinds the conversation only, with a note).
func NewUseCase(
	tickets output.TicketRepository,
	ticketMembers output.TicketMemberRepository,
	sessionState output.SessionStateRepository,
	conv Conversations,
	restorer interfaces.SessionCodeRestoreService,
	opts Options,
) *UseCase {
	if tickets == nil || ticketMembers == nil || sessionState == nil || conv == nil {
		panic("rewind session: required dependency is nil")
	}
	if opts.MaxMessages <= 0 {
		opts.MaxMessages = 200
	}
	return &UseCase{
		tickets:       tickets,
		ticketMembers: ticketMembers,
		sessionState:  sessionState,
		conversations: conv,
		restorer:      restorer,
		leaseTimeout:  opts.LeaseTimeout,
		maxMessages:   opts.MaxMessages,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
