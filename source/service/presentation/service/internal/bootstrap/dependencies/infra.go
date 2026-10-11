package dependencies

import (
	"context"
	"net/http"

	pkgworkers "naokiagents/service/adapters/workers"
	evaluationworker "naokiagents/service/adapters/workers/evaluation"
	llmusagereaper "naokiagents/service/adapters/workers/llmusagereaper"
	storagereaper "naokiagents/service/adapters/workers/storagereaper"
	"naokiagents/service/core/application/interfaces"
	push "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/push"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/presentation/service/internal/bootstrap/llmregistry"
	"naokiagents/services/ecosystem"
)

// EcosystemService is the widest view of the Ecosystems service this host hands
// out. Consumers narrow it where they use it.
type EcosystemService interface {
	ecosystem.Ecosystem
	ecosystem.Maintains
	ecosystem.RunsTools
	ecosystem.Reaches
	ecosystem.Reconciles
}

type InfraDeps struct {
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
	// LLMExchangeTracer and LLMExchangeReaper are nil unless the deployment
	// turned exchange tracing on. They travel together on purpose: a store
	// without its sweep is not the ephemeral store the port promises.
	LLMExchangeTracer  output.LLMExchangeRecorder
	LLMExchangeReader  output.LLMExchangeReader
	LLMExchangeReaper  interface{ Run(context.Context) }
	JobQueue           output.JobQueue
	LLMRegistry        *llmregistry.Registry
	LLMPricing         output.LLMPricingCatalog
	WebSearch          output.WebSearchProvider
	WebFetch           output.WebFetchProvider
	MCP                output.MCPProvider
	BroadcastPublisher output.BroadcastPublisher
	GitHubPushInbox    <-chan push.Command
	DispatchGitHubPush func(context.Context, push.Command) error
}
