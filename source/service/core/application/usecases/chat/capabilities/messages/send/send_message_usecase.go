package send

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

// LLMClient is the chat-specific LLM contract: the standard output port plus
// an explicit PreflightModel hook so the send use case can validate routing
// before opening SSE without runtime type assertions.
type LLMClient interface {
	output.LLMClient
	PreflightModel(model string) error
}

type UseCase struct {
	chats            output.ChatRepository
	loop             agentloop.AgentLoop
	llm              LLMClient
	assistantReads   interfaces.AssistantReadsService
	defaultModel     string
	leaseTimeout     time.Duration
	maxMessages      int
	maxHistoryTokens int
}

type Options struct {
	DefaultModel     string
	LeaseTimeout     time.Duration
	MaxMessages      int
	MaxHistoryTokens int
}

func NewUseCase(
	chats output.ChatRepository,
	loop agentloop.AgentLoop,
	llm LLMClient,
	assistantReads interfaces.AssistantReadsService,
	opts Options,
) *UseCase {
	if chats == nil {
		panic("send chat message: chat repository is required")
	}
	if loop == nil {
		panic("send chat message: agent loop is required")
	}
	if llm == nil {
		panic("send chat message: llm client is required")
	}
	if assistantReads == nil {
		panic("send chat message: assistant reads service is required")
	}
	if opts.LeaseTimeout <= 0 {
		opts.LeaseTimeout = 10 * time.Minute
	}
	if opts.MaxMessages <= 0 {
		opts.MaxMessages = 200
	}
	return &UseCase{
		chats:            chats,
		loop:             loop,
		llm:              llm,
		assistantReads:   assistantReads,
		defaultModel:     opts.DefaultModel,
		leaseTimeout:     opts.LeaseTimeout,
		maxMessages:      opts.MaxMessages,
		maxHistoryTokens: opts.MaxHistoryTokens,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
