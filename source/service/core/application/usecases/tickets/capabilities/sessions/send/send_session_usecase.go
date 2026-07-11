package send

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// LLMClient is the session send LLM contract (routing + preflight).
type LLMClient interface {
	output.LLMClient
	PreflightModel(model string) error
}

type Options struct {
	DefaultModel               string
	LeaseTimeout               time.Duration
	MaxMessages                int
	MaxHistoryTokens           int
	WorklogSnapshotEveryNTurns int
	EnvTTL                     time.Duration
	EnvironmentDomain          string
	PublicBaseURL              string
}

type UseCase struct {
	tickets           output.TicketRepository
	ticketMembers     output.TicketMemberRepository
	sessionState      output.SessionStateRepository
	trackers          output.TicketTrackerRepository
	links             output.VCSRepositoryLinkRepository
	environments      output.EnvironmentRepository
	sessionAgent      interfaces.SessionAgentService
	llm               LLMClient
	defaultModel      string
	leaseTimeout      time.Duration
	maxMessages       int
	maxHistoryTokens  int
	snapshotEvery     int
	environmentDomain string
	publicBaseURL     string
}

func NewUseCase(
	tickets output.TicketRepository,
	ticketMembers output.TicketMemberRepository,
	sessionState output.SessionStateRepository,
	trackers output.TicketTrackerRepository,
	links output.VCSRepositoryLinkRepository,
	environments output.EnvironmentRepository,
	sessionAgent interfaces.SessionAgentService,
	llm LLMClient,
	opts Options,
) *UseCase {
	if tickets == nil || ticketMembers == nil || sessionState == nil || sessionAgent == nil || llm == nil {
		panic("send session: required dependency is nil")
	}
	if opts.LeaseTimeout <= 0 {
		opts.LeaseTimeout = 10 * time.Minute
	}
	if opts.MaxMessages <= 0 {
		opts.MaxMessages = 200
	}
	if opts.WorklogSnapshotEveryNTurns <= 0 {
		opts.WorklogSnapshotEveryNTurns = 3
	}
	return &UseCase{
		tickets:           tickets,
		ticketMembers:     ticketMembers,
		sessionState:      sessionState,
		trackers:          trackers,
		links:             links,
		environments:      environments,
		sessionAgent:      sessionAgent,
		llm:               llm,
		defaultModel:      opts.DefaultModel,
		leaseTimeout:      opts.LeaseTimeout,
		maxMessages:       opts.MaxMessages,
		maxHistoryTokens:  opts.MaxHistoryTokens,
		snapshotEvery:     opts.WorklogSnapshotEveryNTurns,
		environmentDomain: opts.EnvironmentDomain,
		publicBaseURL:     opts.PublicBaseURL,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
