package interfaces

import (
	"context"

	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// AgenticAgentService runs one mention-triggered agentic turn: it assembles
// the agentic toolset (reads, ticket mutations, job dispatch, ask_user) and
// drives the agent loop. Persistence and transport stay in the send use case
// via Events.
type AgenticAgentService interface {
	RunTurn(ctx context.Context, req AgenticAgentTurnRequest) (AgenticAgentTurnResult, error)
}

type AgenticAgentTurnRequest struct {
	AccountID string
	Agent     *organization.Agent
	Ticket    *ticket.Ticket
	ProjectID string
	Model     string
	History   []output.LLMMessage
	LLM       output.LLMClient
	Events    AgenticAgentTurnEvents
}

type AgenticAgentTurnEvents struct {
	// OnConversationAppend persists one loop append (assistant message or
	// tool result). Returning an error aborts the run.
	// Meta carries tool_name / ToHuman previews from the live tool registry.
	OnConversationAppend func(ctx context.Context, msg output.LLMMessage, meta MessageAppendMeta) error
	OnContentDelta       func(ctx context.Context, delta string)
	OnToolCallStarted    func(ctx context.Context, callID, name string, args []byte, preview string)
	OnToolCallFinished   func(ctx context.Context, callID, status, preview string)
	ShouldStop           func(ctx context.Context) (bool, error)
}

type AgenticAgentTurnResult struct {
	StopReason string
	// ProviderErr is why a PROVIDER_ERROR turn failed (nil otherwise).
	ProviderErr        error
	FinalMessage       string
	TokensUsed         int
	CreditsScaled      int64
	CreditsScaleFactor int64
	PlateTokensUsed    int
	PlateCreditsScaled int64
}
