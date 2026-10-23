package send

import (
	"context"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/domain/llmmodelpolicy"
	"naokiagents/service/core/ports/output"
)

type conversationHistory = interfaces.ConversationHistory

// LLMClient is the chat-specific LLM contract: the standard output port plus
// an explicit PreflightModel hook so the send use case can validate routing
// before opening SSE without runtime type assertions.
type LLMClient interface {
	output.LLMClient
	PreflightModel(ctx context.Context, model string) error
}

type UseCase struct {
	models           interfaces.ModelPolicyService
	chats            output.ChatRepository
	conversations    conversationHistory
	loop             agentloop.AgentLoop
	llm              LLMClient
	assistantReads   interfaces.AssistantReadsService
	assistantWrites  interfaces.AssistantWritesService // optional; nil exposes read-only tools
	assistantPlan    interfaces.AssistantPlanService   // optional; nil disables planning mode tools
	webSearch        output.WebSearchProvider          // optional; nil disables web search tool
	mcpProvider      output.MCPProvider                // optional; paired with mcpServers
	mcpServers       interfaces.MCPServersService      // optional; nil disables the MCP meta-tools
	help             interfaces.AssistantHelpService   // optional; nil preserves the existing help surface
	logger           output.Logger
	entitlements     interfaces.EntitlementsService    // optional; nil skips over-quota freeze
	monthlyLimits    interfaces.MonthlyLLMLimitService // optional early refusal before writing a user message
	attachments      interfaces.MessageAttachmentsService
	turnGate         interfaces.TurngateService
	defaultModel     string
	leaseTimeout     time.Duration
	maxMessages      int
	maxHistoryTokens int

	// Optional: how this person wants to be spoken to. Nil leaves the prompt
	// and the tools exactly as without memory.
	userMemory interfaces.UserMemoryService
	// Optional: the organization memory index and memory_read tool. Nil leaves
	// the chat's existing prompt and tool surface unchanged.
	assistantMemory interfaces.AssistantMemoryService

	// Optional: naoki_status and the rule to reach for it. Nil leaves the
	// prompt and the tools as before.
	status interfaces.AssistantStatusService
}

// WithStatus adds naoki_status (where the organization's work stands) and the
// prompt rule that sends status and progress questions to it.
func (u *UseCase) WithStatus(status interfaces.AssistantStatusService) *UseCase {
	u.status = status
	return u
}

// WithMCP enables the MCP meta-tools in the chat. Both the provider and
// the servers service must be non-nil; otherwise MCP stays off (mirrors
// the ticket loops' .WithMCP wiring).
func (u *UseCase) WithMCP(provider output.MCPProvider, servers interfaces.MCPServersService) *UseCase {
	if provider != nil && servers != nil {
		u.mcpProvider = provider
		u.mcpServers = servers
	}
	return u
}

func (u *UseCase) WithEntitlements(entitlements interfaces.EntitlementsService) *UseCase {
	u.entitlements = entitlements
	return u
}

func (u *UseCase) WithMonthlyLLMLimits(limits interfaces.MonthlyLLMLimitService) *UseCase {
	u.monthlyLimits = limits
	return u
}

// WithMemory adds the "How to talk to this person" block to the prompt and
// the naoki_remember_preference tool. logger may be nil.
func (u *UseCase) WithMemory(users interfaces.UserMemoryService, logger output.Logger) *UseCase {
	u.userMemory = users
	if logger != nil {
		u.logger = logger
	}
	return u
}

// WithOrganizationMemory adds the assistant's organization-memory index and
// memory_read tool. logger may be nil.
func (u *UseCase) WithOrganizationMemory(memory interfaces.AssistantMemoryService, logger output.Logger) *UseCase {
	u.assistantMemory = memory
	if logger != nil {
		u.logger = logger
	}
	return u
}

// WithHelpTopics adds only public FAQ notes to the assistant. NAOKIFILE keeps
// its existing unrestricted platform reader through its separate wiring.
func (u *UseCase) WithHelpTopics(help interfaces.AssistantHelpService, logger output.Logger) *UseCase {
	if help != nil {
		u.help = help
		u.logger = logger
		if u.logger == nil {
			u.logger = output.Discard
		}
	}
	return u
}

type Options struct {
	DefaultModel     string
	LeaseTimeout     time.Duration
	MaxMessages      int
	MaxHistoryTokens int
}

func (u *UseCase) WithAttachments(attachments interfaces.MessageAttachmentsService) *UseCase {
	u.attachments = attachments
	return u
}

func NewUseCase(
	chats output.ChatRepository,
	conversations conversationHistory,
	loop agentloop.AgentLoop,
	llm LLMClient,
	assistantReads interfaces.AssistantReadsService,
	assistantWrites interfaces.AssistantWritesService,
	assistantPlan interfaces.AssistantPlanService,
	webSearch output.WebSearchProvider,
	attachments interfaces.MessageAttachmentsService,
	// turnGate lets an interrupt on this replica cancel the running turn at once.
	turnGate interfaces.TurngateService,
	opts Options,
) *UseCase {
	if chats == nil {
		panic("send chat message: chat repository is required")
	}
	if conversations == nil {
		panic("send chat message: conversations service is required")
	}
	if loop == nil {
		panic("send chat message: agent loop is required")
	}
	if llm == nil {
		panic("send chat message: llm client is required")
	}
	if turnGate == nil {
		panic("send chat message: turn gate is required")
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
		turnGate:         turnGate,
		chats:            chats,
		conversations:    conversations,
		loop:             loop,
		llm:              llm,
		assistantReads:   assistantReads,
		assistantWrites:  assistantWrites,
		assistantPlan:    assistantPlan,
		webSearch:        webSearch,
		attachments:      attachments,
		defaultModel:     opts.DefaultModel,
		leaseTimeout:     opts.LeaseTimeout,
		maxMessages:      opts.MaxMessages,
		maxHistoryTokens: opts.MaxHistoryTokens,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// WithModelPolicy applies the organization's model catalog copy (L5).
func (u *UseCase) WithModelPolicy(models interfaces.ModelPolicyService) *UseCase {
	u.models = models
	return u
}

func (u *UseCase) policyModel(ctx context.Context, requested string) (string, error) {
	if u.models == nil {
		return requested, nil
	}
	return u.models.Resolve(ctx, requested, llmmodelpolicy.PurposeChat, u.defaultModel)
}
