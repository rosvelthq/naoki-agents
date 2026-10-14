// Package conversations owns threads and their history: one flat table of
// rows (thr_messages), one row per block, nothing stored that can be derived.
//
// This root package is the public contract. Every command names its
// OrganizationID explicitly: the service never reads a tenant from the
// context, so a caller cannot act on another tenant by accident of wiring.
//
// The service is provider-neutral. Turning history into LLM messages is the
// caller's job (the agent loop), because llm types are its vocabulary.
package conversations

import (
	"context"
	"fmt"
	"time"
)

// Conversations is the service API. The host constructs it with New (wire.go);
// consumers declare the narrow subset they use as their own interface.
type Conversations interface {
	CreateThread(ctx context.Context, cmd CreateThread) (Thread, error)
	GetThread(ctx context.Context, q GetThread) (Thread, error)
	ListThreads(ctx context.Context, q ListThreads) ([]Thread, error)
	// UpdateThread renames, archives or unarchives a thread.
	UpdateThread(ctx context.Context, cmd UpdateThread) (Thread, error)
	// ForkThread creates a thread whose history is the parent's up to a
	// position plus its own rows. Nothing is copied. In the same transaction
	// the parent gets a forked event naming the child and the cut, so every
	// fork is traceable from both sides.
	ForkThread(ctx context.Context, cmd ForkThread) (Thread, error)

	// Append writes rows atomically, in order. Unless Queue is set, they are
	// published: they get the next positions of the thread. Append is
	// idempotent by row id: a row whose ID already exists in the thread is
	// returned as stored instead of written twice (a client or stream retry).
	Append(ctx context.Context, cmd Append) ([]Message, error)
	// AppendSpawned atomically publishes a spawned event and records its
	// database-assigned position as the ticket's assistant-chat origin.
	AppendSpawned(ctx context.Context, cmd AppendSpawned) (Message, error)
	// Publish gives queued rows their positions, in the order given.
	Publish(ctx context.Context, cmd Publish) ([]Message, error)
	// List pages the published history forward from AfterPosition.
	List(ctx context.Context, q List) (Page, error)
	// Tail returns the newest published rows, oldest first. This is the window
	// the agent loop replays — the newest rows, never the oldest. A response is
	// one row, so the window can never cut one in half.
	Tail(ctx context.Context, q Tail) ([]Message, error)
	// ThreadState is the thread's current mode and agent, derived from its
	// last mode_changed and agent_switched events (a fork inherits its
	// parent's state at the fork point). The loader injects it into every
	// turn, whether or not the event is inside the replayed window.
	ThreadState(ctx context.Context, q GetThread) (ThreadState, error)
	// LatestEvents returns, per thread, its newest published event of one
	// kind (a fork sees its parent's up to the fork point). Threads without
	// one, and threads of another organization, are absent from the map.
	LatestEvents(ctx context.Context, q LatestEvents) (map[string]Message, error)
	// Queued returns the rows waiting to be published, oldest first.
	Queued(ctx context.Context, q Queued) ([]Message, error)
	GetMessage(ctx context.Context, q GetMessage) (Message, error)
	// ReplacePayload rewrites a row's payload in place.
	ReplacePayload(ctx context.Context, cmd ReplacePayload) (Message, error)
	EditUserMessage(ctx context.Context, cmd EditUserMessage) (Message, error)
	DeleteUserMessage(ctx context.Context, cmd DeleteUserMessage) error
	// Redact removes Payload.LLM from matching rows, keeping the rows.
	Redact(ctx context.Context, cmd Redact) (int, error)

	// AcquireLease takes a free or expired lease. Re-acquiring with the
	// holder's own LeaseID refreshes it (the heartbeat of long turns).
	AcquireLease(ctx context.Context, cmd AcquireLease) (Lease, error)
	ReleaseLease(ctx context.Context, cmd ReleaseLease) error
	// TouchLease restarts the clock of a lease its holder still owns: the
	// heartbeat of long turns. ErrLeaseLost when the lease is gone or taken.
	TouchLease(ctx context.Context, cmd TouchLease) error

	// ListVersionMarks returns marks for finished turns visible in a thread's
	// fork lineage. Marks are keyed by turn because a child sees parent turns.
	ListVersionMarks(ctx context.Context, q ListVersionMarks) ([]VersionMark, error)
	// SetVersionMark replaces one mark. A nil result means the empty mark was
	// deleted (name nil and favorite false).
	SetVersionMark(ctx context.Context, cmd SetVersionMark) (*VersionMark, error)
}

// ThreadType is the kind of conversation. ASSISTANT is the assistant chat,
// CHAT the conversation of an interactive session, DISCUSSION a ticket's
// discussion, SYSTEM system-owned threads.
type ThreadType string

const (
	ThreadAssistant  ThreadType = "ASSISTANT"
	ThreadChat       ThreadType = "CHAT"
	ThreadDiscussion ThreadType = "DISCUSSION"
	ThreadSystem     ThreadType = "SYSTEM"
)

func (t ThreadType) Valid() bool {
	switch t {
	case ThreadAssistant, ThreadChat, ThreadDiscussion, ThreadSystem:
		return true
	}
	return false
}

type Thread struct {
	OrganizationID  string
	ID              string
	Type            ThreadType
	Title           *string
	Name            *string
	CreatedBy       *string
	AssignedAgentID *string
	// TicketID is the ticket this thread belongs to, if any. It is an opaque
	// id owned by the work side.
	TicketID *string
	// ForkedFromThreadID and ForkedAtPosition are set on forks: the history
	// is the parent's rows up to ForkedAtPosition, then this thread's own.
	ForkedFromThreadID *string
	ForkedAtPosition   *int64
	CreatedAt          time.Time
	UpdatedAt          time.Time
	ArchivedAt         *time.Time
}

type CreateThread struct {
	OrganizationID  string
	Type            ThreadType
	Title           *string
	Name            *string
	CreatedBy       *string
	AssignedAgentID *string
	TicketID        *string
	// Members are the human accounts with access; the first is the owner.
	Members []string
}

type GetThread struct {
	OrganizationID string
	ThreadID       string
}

type ListThreads struct {
	OrganizationID string
	// AccountID limits to threads where the account is a member; empty means
	// every thread of the organization that matches the other filters.
	AccountID string
	Type      ThreadType
	TicketID  string
	// Archived selects archived threads only (true) or active threads only
	// (false). Newest activity first.
	Archived bool
}

// UpdateThread changes only the fields that are set. An empty Title or Name
// clears it.
type UpdateThread struct {
	OrganizationID string
	ThreadID       string
	Title          *string
	Name           *string
	Archived       *bool
}

type ForkThread struct {
	OrganizationID string
	ThreadID       string
	// AtPosition is the last position of the parent's history the fork
	// keeps: a published position of its history, or 0 for none of it.
	AtPosition int64
	CreatedBy  *string
	// TargetTicketID attaches the child to this ticket. Nil preserves the
	// parent's ticket attachment, which is the restore/rewind behavior.
	TargetTicketID *string
}

// NewMessage is a row to append. ID is optional but recommended: callers
// that stream before they persist assign it first (uuidv7) so the stream and
// the stored row share one id, and so a retried Append is a no-op.
type NewMessage struct {
	ID        string
	Type      Type
	AccountID *string
	// AgentID nil on an agent row means the platform's own agent.
	AgentID *string
	// ParentMessageID makes the row a one-level reply (DISCUSSION/SYSTEM).
	ParentMessageID *string
	TurnID          *string
	ToolCallID      *string
	Payload         Payload
}

type Append struct {
	OrganizationID string
	ThreadID       string
	Messages       []NewMessage
	// Queue stores the rows without positions: they wait outside the history
	// until Publish (a message sent while a turn is running).
	Queue bool
}

type AppendSpawned struct {
	OrganizationID string
	ThreadID       string
	TicketID       string
	TicketKind     string
	Name           string
}

type Publish struct {
	OrganizationID string
	ThreadID       string
	MessageIDs     []string
}

type List struct {
	OrganizationID string
	ThreadID       string
	AfterPosition  int64
	Limit          int
}

type Page struct {
	Messages []Message
	// Next is the AfterPosition of the next page; zero when there is none.
	Next int64
}

type Tail struct {
	OrganizationID string
	ThreadID       string
	// MaxRows bounds the window.
	MaxRows int
	// BeforePosition, when positive, returns the newest rows strictly before
	// it: the page above the one a client already has. Zero = the newest.
	BeforePosition int64
}

// ThreadState is derived, never stored: empty fields mean "the default".
type ThreadState struct {
	Mode    string
	AgentID string
	// OpenTurnID is the newest published user row: the turn new agent rows
	// belong to. Empty when no user has written yet.
	OpenTurnID string
	// LastInterruptPosition is the position of the newest interrupt_requested
	// event (0 = none). A running turn stops when it is past the position of
	// the row that opened the turn — readable from any replica.
	LastInterruptPosition int64
	// RunningTurnID is OpenTurnID while that turn has no turn_ended yet: a
	// turn is in progress. On a DISCUSSION a comment counts only once an
	// agent row joins its turn; a plain human comment never runs. A turn killed
	// mid-way (a crashed replica) never writes turn_ended, so this can outlive
	// it until the next user row.
	RunningTurnID string
}

// MaxLatestEventsThreads bounds one LatestEvents read.
const MaxLatestEventsThreads = 200

// LatestEvents reads the newest event of Kind in each of ThreadIDs: the
// session state a turn injects, or the states a status read lists.
type LatestEvents struct {
	OrganizationID string
	ThreadIDs      []string
	Kind           EventKind
}

type Queued struct {
	OrganizationID string
	ThreadID       string
}

// Commands addressed to one message take ThreadID optionally: the message's
// key is (OrganizationID, MessageID), and callers that only hold a message id
// (deferred publish, edits of a queued message) must still reach it. When
// ThreadID is set, the message must belong to it.

type GetMessage struct {
	OrganizationID string
	ThreadID       string
	MessageID      string
}

type ReplacePayload struct {
	OrganizationID string
	ThreadID       string
	MessageID      string
	Payload        Payload
}

type EditUserMessage struct {
	OrganizationID string
	ThreadID       string
	MessageID      string
	// AccountID must be the author: nobody edits someone else's message.
	AccountID string
	Text      string
}

type DeleteUserMessage struct {
	OrganizationID string
	ThreadID       string
	MessageID      string
	AccountID      string
}

type Redact struct {
	OrganizationID string
	// ThreadID empty means every thread of the organization.
	ThreadID string
	Types    []Type
	// Before limits to rows created before this instant.
	Before time.Time
}

// LeaseKind names the two send slots a thread has: a human-started send and
// an agentic send. One agent is active per thread at a time.
type LeaseKind string

const (
	LeaseSend    LeaseKind = "send"
	LeaseAgentic LeaseKind = "agentic"
)

// AcquireLease serializes sends. Authorization is the caller's: the lease
// only serializes sends.
type AcquireLease struct {
	OrganizationID string
	ThreadID       string
	Kind           LeaseKind
	AccountID      string
	LeaseID        string
	// Timeout lets a lease older than this be taken over.
	Timeout time.Duration
}

type Lease struct {
	ID        string
	Kind      LeaseKind
	AccountID string
	StartedAt time.Time
}

type TouchLease struct {
	OrganizationID string
	ThreadID       string
	Kind           LeaseKind
	LeaseID        string
}

type ReleaseLease struct {
	OrganizationID string
	ThreadID       string
	Kind           LeaseKind
	LeaseID        string
}

// VersionMark is the optional label and favorite state for one finished turn.
type VersionMark struct {
	TurnID    string
	Name      *string
	Favorite  bool
	UpdatedAt time.Time
}

type ListVersionMarks struct {
	OrganizationID string
	ThreadID       string
}

type SetVersionMark struct {
	OrganizationID string
	TurnID         string
	TicketID       string
	Name           *string
	Favorite       bool
	UpdatedBy      string
}

// invalid wraps ErrInvalid with the field that failed.
func invalid(field, why string) error {
	return fmt.Errorf("%w: %s %s", ErrInvalid, field, why)
}

func requireOrg(org string) error {
	if org == "" {
		return invalid("OrganizationID", "is required")
	}
	return nil
}

func requireThread(org, thread string) error {
	if err := requireOrg(org); err != nil {
		return err
	}
	if thread == "" {
		return invalid("ThreadID", "is required")
	}
	return nil
}
