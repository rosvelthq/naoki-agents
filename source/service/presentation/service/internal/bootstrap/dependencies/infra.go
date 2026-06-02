package dependencies

import (
	"context"

	pkgworkers "naokiagents/service/adapters/workers"
	evaluationworker "naokiagents/service/adapters/workers/evaluation"
	"naokiagents/service/presentation/service/internal/bootstrap/llmregistry"
	pushevent "naokiagents/service/core/application/usecases/vcs/webhooks/push"
	"naokiagents/service/core/ports/output"
)

type InfraDeps struct {
	AuthProvider                 output.AuthProvider
	PermissionEnforcer           output.PermissionEnforcer
	EnvironmentsProvider         output.EnvironmentsProvider
	VCSRegistry                  output.VCSProviderRegistry
	VCSWebhookSecret             string
	VCSInstallSuccessRedirectURL string
	VCSOAuthRedirectURL          string

	WorkerPool         *pkgworkers.Pool
	Reaper             *evaluationworker.Reaper
	JobQueue           output.JobQueue
	LLMRegistry        *llmregistry.Registry
	WebSearch          output.WebSearchProvider
	WebFetch           output.WebFetchProvider
	BroadcastPublisher output.BroadcastPublisher
	GitHubPushInbox    <-chan pushevent.Command
	DispatchGitHubPush func(context.Context, pushevent.Command) error
}
