package dependencyanalyzer

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/ports/output"
)

// Deps are the outbound ports required by the dependency analyzer service.
type Deps struct {
	Tickets       output.TicketRepository
	Trackers      output.TicketTrackerRepository
	Links         output.VCSRepositoryLinkRepository
	Installations output.VCSInstallationRepository
	VCS           output.VCSProviderRegistry
	Events        output.TicketEventRepository
	TicketMove    ticketmove.TicketMoveService
	EventAppend   interfaces.TicketEventAppendService
	Logger        output.Logger
}

// Service detects ticket-to-ticket blockers at preflight, post-publish, and manual IN_PROGRESS moves.
type Service interface {
	AnalyzeDependencies(ctx context.Context, ticketID string) (AnalyzeResult, error)
	ApplyBlocker(ctx context.Context, orgID, dependentTicketID string, blocker DetectedBlocker) error
	ApplySuggestions(ctx context.Context, orgID, ticketID, jobID string, blockers []DetectedBlocker) error
	BeforeMoveToInProgress(ctx context.Context, orgID, ticketID string) error
	// WireOnStart is deprecated for TICKETS_EVALUATION (agent-owned naoki_create_relation).
	// Retained for tests and legacy callers; execution uses PreflightCheck/PostPublishCheck.
	WireOnStart(ctx context.Context, orgID, ticketID, jobID string) error
	PreflightCheck(ctx context.Context, orgID, ticketID, jobID string) (*DetectedBlocker, error)
	// PostPublishCheck compares shipped diff paths with peer open exec PR file lists.
	//
	// Deprecated: file overlap only; no migration or textual rules. IP-438.
	PostPublishCheck(ctx context.Context, orgID, ticketID, jobID string, shippedPaths []string) (*DetectedBlocker, error)
}

type service struct {
	deps  Deps
	cache *prFileCache
	log   output.Logger
}

var _ Service = (*service)(nil)

// New returns a wired dependency analyzer service.
func New(deps Deps) Service {
	log := deps.Logger
	if log == nil {
		log = output.Discard
	}
	return &service{deps: deps, cache: newPRFileCache(), log: log}
}

// NewStub returns a no-op analyzer for tests where deps are not wired yet.
func NewStub() Service {
	return &service{cache: newPRFileCache(), log: output.Discard}
}
