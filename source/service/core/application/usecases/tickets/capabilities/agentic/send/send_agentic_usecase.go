package send

import (
	"context"
	"time"

	"naokiagents/service/core/application/interfaces"
	agentlooptools "naokiagents/service/core/application/library/tools"
	agenticlib "naokiagents/service/core/application/usecases/tickets/capabilities/agentic/library"
	sessionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	"naokiagents/service/core/domain/llmmodelpolicy"
	"naokiagents/service/core/ports/output"
)

// LLMClient is the agentic send LLM contract (routing + preflight).
type LLMClient interface {
	output.LLMClient
	PreflightModel(ctx context.Context, model string) error
}

type Options struct {
	DefaultModel     string
	MaxMessages      int
	MaxHistoryTokens int
	LeaseTimeout     time.Duration
}

type UseCase struct {
	models        interfaces.ModelPolicyService
	tickets       output.TicketRepository
	orgAgents     output.OrgAgentRepository
	leases        output.AgenticThreadLeaseRepository
	llm           LLMClient
	entitlements  interfaces.EntitlementsService
	monthlyLimits interfaces.MonthlyLLMLimitService
	attachments   interfaces.MessageAttachmentsService
	defaultModel  string
	maxMessages   int
	leaseTimeout  time.Duration
	runtime       agenticlib.Runtime
}

func (u *UseCase) WithAttachments(attachments interfaces.MessageAttachmentsService) *UseCase {
	u.attachments = attachments
	u.runtime.Attachments = attachments
	return u
}

func (u *UseCase) WithReferenceHints(provider agentlooptools.Provisioner, environments output.EnvironmentRepository) *UseCase {
	u.runtime.Provider = provider
	u.runtime.Environments = environments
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

func NewUseCase(
	tickets output.TicketRepository,
	conversations sessionlib.ConversationHistory,
	trackers output.TicketTrackerRepository,
	links output.VCSRepositoryLinkRepository,
	orgAgents output.OrgAgentRepository,
	resolveSystem agenticlib.ResolveSystemFunc,
	agent interfaces.AgenticAgentService,
	leases output.AgenticThreadLeaseRepository,
	broadcast interfaces.BroadcastService,
	llm LLMClient,
	logger output.Logger,
	// turnGate lets an interrupt on this replica cancel the running turn at once.
	turnGate interfaces.TurngateService,
	opts Options,
) *UseCase {
	if tickets == nil || conversations == nil || trackers == nil || orgAgents == nil || resolveSystem == nil || agent == nil || leases == nil || llm == nil || turnGate == nil {
		panic("send agentic: required dependency is nil")
	}
	if opts.MaxMessages <= 0 {
		opts.MaxMessages = 200
	}
	if opts.LeaseTimeout <= 0 {
		opts.LeaseTimeout = 10 * time.Minute
	}
	return &UseCase{
		tickets:      tickets,
		orgAgents:    orgAgents,
		leases:       leases,
		llm:          llm,
		defaultModel: opts.DefaultModel,
		maxMessages:  opts.MaxMessages,
		leaseTimeout: opts.LeaseTimeout,
		runtime: agenticlib.Runtime{
			TurnGate:         turnGate,
			Tickets:          tickets,
			Conversations:    conversations,
			Trackers:         trackers,
			Links:            links,
			ResolveSystem:    resolveSystem,
			Agent:            agent,
			Leases:           leases,
			Broadcast:        broadcast,
			LLM:              llm,
			Logger:           logger,
			MaxMessages:      opts.MaxMessages,
			MaxHistoryTokens: opts.MaxHistoryTokens,
		},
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
	return u.models.Resolve(ctx, requested, llmmodelpolicy.PurposeAgentic, u.defaultModel)
}
