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
	"naokiagents/service/core/ports/output/pod"
	"naokiagents/service/presentation/service/internal/bootstrap/llmregistry"
)

type InfraDeps struct {
	AuthProvider                 output.AuthProvider
	BillingProvider              output.BillingProvider
	PermissionEnforcer           output.PermissionEnforcer
	PodDriver         pod.Driver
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
	StorageReaper      *storagereaper.Reaper
	LLMUsageReaper     *llmusagereaper.Reaper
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
