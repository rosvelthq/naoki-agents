package send

import (
	"context"
	agentlooptools "naokiagents/service/core/application/library/tools"
	"time"

	"naokiagents/service/core/application/interfaces"
	sessionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	"naokiagents/service/core/domain/llmmodelpolicy"
	"naokiagents/service/core/ports/output"
)

// LLMClient is the session send LLM contract (routing + preflight).
type LLMClient interface {
	output.LLMClient
	PreflightModel(ctx context.Context, model string) error
}

type Options struct {
	DefaultModel      string
	LeaseTimeout      time.Duration
	MaxMessages       int
	MaxHistoryTokens  int
	EnvTTL            time.Duration
	EnvironmentDomain string
	PublicBaseURL     string
}

type UseCase struct {
	models        interfaces.ModelPolicyService
	tickets       output.TicketRepository
	sessionState  output.SessionStateRepository
	attachments   interfaces.MessageAttachmentsService
	llm           LLMClient
	entitlements  interfaces.EntitlementsService
	monthlyLimits interfaces.MonthlyLLMLimitService
	defaultModel  string
	leaseTimeout  time.Duration
	maxMessages   int
	runtime       sessionlib.Runtime
}

func (u *UseCase) WithAttachments(attachments interfaces.MessageAttachmentsService) *UseCase {
	u.attachments = attachments
	u.runtime.Attachments = attachments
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

func (u *UseCase) WithBroadcast(broadcast interfaces.BroadcastService) *UseCase {
	u.runtime.Broadcast = broadcast
	return u
}

// WithDirectives adds the organization's matching directives to the system prompt.
func (u *UseCase) WithDirectives(directives sessionlib.DirectiveLoader) *UseCase {
	u.runtime.Directives = directives
	return u
}

// WithMemory adds the person's communication preferences and the project's
// memory section to the session system prompt. logger may be nil.
func (u *UseCase) WithMemory(users interfaces.UserMemoryService, sessions interfaces.SessionMemoryService, logger output.Logger) *UseCase {
	u.runtime.UserMemory = users
	u.runtime.SessionMemory = sessions
	u.runtime.Logger = logger
	return u
}

func NewUseCase(
	tickets output.TicketRepository,
	conversations sessionlib.ConversationHistory,
	ticketMembers output.TicketMemberRepository,
	sessionState output.SessionStateRepository,
	trackers output.TicketTrackerRepository,
	links output.VCSRepositoryLinkRepository,
	environments output.EnvironmentRepository,
	sessionAgent interfaces.SessionAgentService,
	llm LLMClient,
	turnGate interfaces.TurngateService,
	opts Options,
) *UseCase {
	if tickets == nil || conversations == nil || ticketMembers == nil || sessionState == nil || sessionAgent == nil || llm == nil {
		panic("send session: required dependency is nil")
	}
	if opts.LeaseTimeout <= 0 {
		opts.LeaseTimeout = 10 * time.Minute
	}
	if opts.MaxMessages <= 0 {
		opts.MaxMessages = 200
	}
	return &UseCase{
		tickets:      tickets,
		sessionState: sessionState,
		llm:          llm,
		defaultModel: opts.DefaultModel,
		leaseTimeout: opts.LeaseTimeout,
		maxMessages:  opts.MaxMessages,
		runtime: sessionlib.Runtime{
			Tickets:           tickets,
			Conversations:     conversations,
			TicketMembers:     ticketMembers,
			SessionState:      sessionState,
			Trackers:          trackers,
			Links:             links,
			Environments:      environments,
			SessionAgent:      sessionAgent,
			LLM:               llm,
			TurnGate:          turnGate,
			MaxMessages:       opts.MaxMessages,
			MaxHistoryTokens:  opts.MaxHistoryTokens,
			EnvironmentDomain: opts.EnvironmentDomain,
			PublicBaseURL:     opts.PublicBaseURL,
		},
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// WithModelPolicy applies the organization's model catalog copy (L5).
// WithReferenceHints lets the session resolve a preview selection to source
// locations before the turn, in workspaces that are already running.
func (u *UseCase) WithReferenceHints(provider agentlooptools.Provisioner) *UseCase {
	u.runtime.ReferenceProvider = provider
	return u
}

func (u *UseCase) WithModelPolicy(models interfaces.ModelPolicyService) *UseCase {
	u.models = models
	return u
}

func (u *UseCase) policyModel(ctx context.Context, requested string) (string, error) {
	if u.models == nil {
		return requested, nil
	}
	return u.models.Resolve(ctx, requested, llmmodelpolicy.PurposeSession, u.defaultModel)
}
