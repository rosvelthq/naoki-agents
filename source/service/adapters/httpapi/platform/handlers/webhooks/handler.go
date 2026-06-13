package webhooks

import (
	installation "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/installation"
	mergereview "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/mergereview"
	mergecomment "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/mergecomment"
	mergerequest "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/mergerequest"
	push "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/push"
)

// Handler receives and validates incoming VCS webhooks, then dispatches to
// the relevant use case. Each use case pointer may be nil — the handler
// simply logs and 200s when no consumer is registered, which keeps the
// webhook endpoint forward-compatible with new event types and lets
// individual event dispatchers stay optional until their owning plan wires
// real logic in.
type Handler struct {
	githubSecret                  []byte
	installationEvent             *installation.UseCase
	pullRequestEvent              *mergerequest.UseCase
	pullRequestReviewEvent        *mergereview.UseCase
	pullRequestReviewCommentEvent *mergecomment.UseCase
	pushEvent                     *push.UseCase
}

// NewHandler creates a webhook handler. Pass nil or empty secret to disable
// signature validation (only useful in fully isolated tests). Any of the use
// case pointers may be nil — the corresponding event is still acked with 200.
func NewHandler(
	githubWebhookSecret string,
	installationEvent *installation.UseCase,
	pullRequestEvent *mergerequest.UseCase,
	pullRequestReviewEvent *mergereview.UseCase,
	pullRequestReviewCommentEvent *mergecomment.UseCase,
	pushEvent *push.UseCase,
) *Handler {
	return &Handler{
		githubSecret:                  []byte(githubWebhookSecret),
		installationEvent:             installationEvent,
		pullRequestEvent:              pullRequestEvent,
		pullRequestReviewEvent:        pullRequestReviewEvent,
		pullRequestReviewCommentEvent: pullRequestReviewCommentEvent,
		pushEvent:                     pushEvent,
	}
}
