package dependencies

import (
	"context"

	pkgworkers "naokiagents/service/adapters/workers"
	evaluationworker "naokiagents/service/adapters/workers/evaluation"
	"naokiagents/service/presentation/service/internal/bootstrap/llmregistry"
	push "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/push"
	"naokiagents/service/core/application/interfaces"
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
	WorkerActivity     interfaces.WorkerActivityService
	Reaper             *evaluationworker.Reaper
	JobQueue           output.JobQueue
	LLMRegistry        *llmregistry.Registry
	WebSearch          output.WebSearchProvider
	WebFetch           output.WebFetchProvider
	BroadcastPublisher output.BroadcastPublisher
	GitHubPushInbox    <-chan push.Command
	DispatchGitHubPush func(context.Context, push.Command) error
}
