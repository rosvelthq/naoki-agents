package dependencies

import (
	"context"
	"net/http"

	pkgworkers "naokiagents/service/adapters/workers"
	evaluationworker "naokiagents/service/adapters/workers/evaluation"
	llmusagereaper "naokiagents/service/adapters/workers/llmusagereaper"
	memorypromoter "naokiagents/service/adapters/workers/memorypromoter"
	memoryreaper "naokiagents/service/adapters/workers/memoryreaper"
	storagereaper "naokiagents/service/adapters/workers/storagereaper"
	"naokiagents/service/core/application/interfaces"
	push "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/push"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/presentation/service/internal/bootstrap/llmregistry"
	"naokiagents/services/conversations"
	"naokiagents/services/ecosystem"
)

// EcosystemService is the widest view of the Ecosystems service this host hands
// out. Consumers narrow it where they use it.
type EcosystemService interface {
	ecosystem.Ecosystem
	ecosystem.Maintains
	ecosystem.RunsTools
	ecosystem.OpensTerminals
	ecosystem.Reaches
	ecosystem.Reconciles
}

type InfraDeps struct {
	// Conversations is the conversations service. Handlers that read threads
	// directly (/v2) take it by constructor; the org-scoped graph gets it
	// through composition.RegisterDeps.
	Conversations conversations.Conversations
	// Logger is the structured application logger.
	Logger output.Logger

	AuthProvider       output.AuthProvider
	BillingProvider    output.BillingProvider
	PermissionEnforcer output.PermissionEnforcer
	// Ecosystem is the configured adapter seen through the Ecosystems service
	// contract plus its optional interfaces.
	//
	// It is wider than ecosystem.Ecosystem because the host is the one place that
	// hands the service out, and different consumers need different slices: the
	// reaper needs Maintains, the tools host needs RunsTools, most callers need
	// neither. Each declares its own narrow port and receives this. Whether an
	// optional part actually works is still the Declaration's answer and not this
	// type's.
	Ecosystem                    EcosystemService
	EnvironmentRoutingReader     output.EnvironmentRoutingReader
	VCSRegistry                  output.VCSProviderRegistry
	VCSWebhookSecret             string
	VCSInstallSuccessRedirectURL string
	VCSOAuthRedirectURL          string

	WorkerPool         *pkgworkers.Pool
	WorkerActivity     interfaces.WorkerActivityService
	Reaper             *evaluationworker.Reaper
	EnvironmentReaper  interface{ Run(context.Context) }
	SupabaseReconciler interface{ Run(context.Context) }
	EnvironmentProxy   interface {
		Wrap(http.Handler) http.Handler
	}
	StorageReaper  *storagereaper.Reaper
	LLMUsageReaper *llmusagereaper.Reaper
	MemoryReaper   *memoryreaper.Reaper
	JobQueue       output.JobQueue
	LLMRegistry    *llmregistry.Registry
	LLMPricing     output.LLMPricingCatalog
	LLMModels      output.LLMModelCatalog
	// OrgKeys is nil when no KMS key or local master key is configured.
	OrgKeys interfaces.OrgKeysService
	// PreviewLimits caps preview boots by resources and sweeps monthly overuse.
	PreviewLimits      interfaces.PreviewLimitsService
	WebSearch          output.WebSearchProvider
	WebFetch           output.WebFetchProvider
	MCP                output.MCPProvider
	BroadcastPublisher output.BroadcastPublisher
	GitHubPushInbox    <-chan push.Command
	DispatchGitHubPush func(context.Context, push.Command) error

	// MemoryPromoter proposes platform notes from lessons several
	// organizations learned; nil when no LLM registry is wired.
	MemoryPromoter *memorypromoter.Promoter
	// MemoryPromotion is maintenance-only (cross-organization reads). Only the
	// promoter and the internal proposals export may hold it.
	MemoryPromotion output.MemoryPromotion
}
