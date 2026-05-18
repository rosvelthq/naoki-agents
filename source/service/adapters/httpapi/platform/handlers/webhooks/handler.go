package webhooks

import (
	installationevent "naokiagents/service/core/application/usecases/vcs/webhooks/installation"
	issuecommentevent "naokiagents/service/core/application/usecases/vcs/webhooks/issuecomment"
	pullrequestreviewevent "naokiagents/service/core/application/usecases/vcs/webhooks/prreview"
	pullrequestreviewcommentevent "naokiagents/service/core/application/usecases/vcs/webhooks/prreviewcomment"
	pullrequestevent "naokiagents/service/core/application/usecases/vcs/webhooks/pullrequest"
	pushevent "naokiagents/service/core/application/usecases/vcs/webhooks/push"
)

// Handler receives and validates incoming VCS webhooks, then dispatches to
// the relevant use case. Each use case pointer may be nil — the handler
// simply logs and 200s when no consumer is registered, which keeps the
// webhook endpoint forward-compatible with new event types and lets
// individual event dispatchers stay optional until their owning plan wires
// real logic in.
type Handler struct {
	githubSecret                  []byte
	installationEvent             *installationevent.UseCase
	pullRequestEvent              *pullrequestevent.UseCase
	pullRequestReviewEvent        *pullrequestreviewevent.UseCase
	pullRequestReviewCommentEvent *pullrequestreviewcommentevent.UseCase
	issueCommentEvent             *issuecommentevent.UseCase
	pushEvent                     *pushevent.UseCase
}

// NewHandler creates a webhook handler. Pass nil or empty secret to disable
// signature validation (only useful in fully isolated tests). Any of the use
// case pointers may be nil — the corresponding event is still acked with 200.
func NewHandler(
	githubWebhookSecret string,
	installationEvent *installationevent.UseCase,
	pullRequestEvent *pullrequestevent.UseCase,
	pullRequestReviewEvent *pullrequestreviewevent.UseCase,
	pullRequestReviewCommentEvent *pullrequestreviewcommentevent.UseCase,
	issueCommentEvent *issuecommentevent.UseCase,
	pushEvent *pushevent.UseCase,
) *Handler {
	return &Handler{
		githubSecret:                  []byte(githubWebhookSecret),
		installationEvent:             installationEvent,
		pullRequestEvent:              pullRequestEvent,
		pullRequestReviewEvent:        pullRequestReviewEvent,
		pullRequestReviewCommentEvent: pullRequestReviewCommentEvent,
		issueCommentEvent:             issueCommentEvent,
		pushEvent:                     pushEvent,
	}
}
