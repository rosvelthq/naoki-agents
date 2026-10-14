package interfaces

import (
	"context"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// SessionAgentService runs one interactive session agent turn.
type SessionAgentService interface {
	RunTurn(ctx context.Context, req SessionAgentTurnRequest) (SessionAgentTurnResult, error)
}

// SessionAgentTurnRequest scopes one session agent loop run.
type SessionAgentTurnRequest struct {
	AccountID string
	Ticket    *ticket.Ticket
	ProjectID string
	OrgID     string
	// ThreadID is the session chat thr_threads.id (usage plate for this conversation).
	ThreadID string
	Model    string
	History  []output.LLMMessage
	LLM      output.LLMClient
	Events   SessionAgentTurnEvents
	// MemoryUse carries prompt-body and successful memory_read deliveries to
	// the turn boundary, where they are persisted in one batch.
	MemoryUse MemoryUseCollector
	// TurnID is the thread turn this run belongs to; the session state it
	// produces names it, since that state can land while the next turn runs.
	TurnID string
}

// MessageAppendMeta carries encode enrichment from the agent tool registry
// into the persist path (tool_name, ToHuman previews).
type MessageAppendMeta struct {
	ResultHuman     string
	NameByCallID    map[string]string
	PreviewByCallID map[string]string
}

// SessionAgentTurnEvents are optional callbacks for SSE / persistence.
type SessionAgentTurnEvents struct {
	OnConversationAppend    func(ctx context.Context, msg output.LLMMessage, meta MessageAppendMeta) error
	OnContentDelta          func(ctx context.Context, delta string)
	OnToolCallStarted       func(ctx context.Context, callID, name string, args []byte, preview string)
	OnToolCallFinished      func(ctx context.Context, callID, status, preview string)
	OnEnvironmentBooting    func(ctx context.Context, environmentID, ticketID, message string)
	OnEnvironmentReady      func(ctx context.Context, environmentID string, endpoints []map[string]any)
	OnEnvironmentFailed     func(ctx context.Context, code, message string)
	OnSessionSummaryUpdated func(ctx context.Context, name, description string)
	OnKeepalive             func(ctx context.Context)
	// PullInboundMessages injects queued next_iteration user messages between loop iterations.
	PullInboundMessages func(ctx context.Context) ([]output.LLMMessage, error)
	ShouldStop          func(ctx context.Context) (bool, error)
}

// SessionAgentTurnResult is the terminal outcome of a session agent turn.
type SessionAgentTurnResult struct {
	StopReason string
	// ProviderErr is why a PROVIDER_ERROR turn failed (nil otherwise).
	ProviderErr        error
	FinalMessage       string
	TokensUsed         int
	CreditsScaled      int64
	CreditsScaleFactor int64
	PlateTokensUsed    int
	PlateCreditsScaled int64
	// HeadSHA and Branch are the commit the primary workspace was at after
	// the turn's persist (see sessionagent.persistFanout). Empty when the
	// session has no workspace or the head could not be read.
	HeadSHA string
	Branch  string
}
