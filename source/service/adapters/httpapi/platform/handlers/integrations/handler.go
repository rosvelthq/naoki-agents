package integrations

import (
	slackdisconnect "naokiagents/service/core/application/usecases/slack/disconnect"
	completeslack "naokiagents/service/core/application/usecases/slack/oauth/complete"
	startslack "naokiagents/service/core/application/usecases/slack/oauth/start"
	slackstatus "naokiagents/service/core/application/usecases/slack/status"
	completeinstall "naokiagents/service/core/application/usecases/vcs/capabilities/installations/complete"
	startinstall "naokiagents/service/core/application/usecases/vcs/capabilities/installations/start"
	completeoauth "naokiagents/service/core/application/usecases/vcs/capabilities/oauth/complete"
	startoauth "naokiagents/service/core/application/usecases/vcs/capabilities/oauth/start"
)

// Handler hosts the integrations endpoints. The GitHub App install flow and
// the GitHub OAuth (user) flow are deliberately isolated under
// /v1/integrations/github/... so they do not share routing or DTOs with
// organization-scoped resources.
type Handler struct {
	startGitHubInstall    *startinstall.UseCase
	completeGitHubInstall *completeinstall.UseCase
	successRedirectURL    string

	// User OAuth (plan 07). Optional — nil if user OAuth is not configured.
	startUserOAuth           *startoauth.UseCase
	completeUserOAuth        *completeoauth.UseCase
	oauthCallbackRedirectURL string

	// Slack (incoming-webhook) OAuth. Optional — nil if Slack is not configured.
	startSlackOAuth          *startslack.UseCase
	completeSlackOAuth       *completeslack.UseCase
	slackStatus              *slackstatus.UseCase
	slackDisconnect          *slackdisconnect.UseCase
	slackCallbackRedirectURL string
}

// NewHandler wires the integrations handler for the App install flow.
// User-OAuth flows are attached with WithUserOAuth.
func NewHandler(
	start *startinstall.UseCase,
	complete *completeinstall.UseCase,
	successRedirectURL string,
) *Handler {
	return &Handler{
		startGitHubInstall:    start,
		completeGitHubInstall: complete,
		successRedirectURL:    successRedirectURL,
	}
}

// UserOAuthDeps groups the plan-07 use cases so the wiring of Handler stays
// readable. Any nil field disables the corresponding HTTP endpoint.
type UserOAuthDeps struct {
	Start                    *startoauth.UseCase
	Complete                 *completeoauth.UseCase
	OAuthCallbackRedirectURL string
}

// WithUserOAuth returns the handler with OAuth-user use cases attached.
// Separate from NewHandler so the install flow can be deployed alone.
func (h *Handler) WithUserOAuth(deps UserOAuthDeps) *Handler {
	h.startUserOAuth = deps.Start
	h.completeUserOAuth = deps.Complete
	h.oauthCallbackRedirectURL = deps.OAuthCallbackRedirectURL
	return h
}

// UserOAuthEnabled reports whether the OAuth-user endpoints are wired.
// Used by the router to decide whether to register those routes.
func (h *Handler) UserOAuthEnabled() bool {
	return h.startUserOAuth != nil && h.completeUserOAuth != nil
}

// InstallEnabled reports whether the GitHub App install endpoints are wired.
// The handler may exist purely to host Slack (no GitHub install), so install
// routes must be gated on this rather than on the handler being non-nil.
func (h *Handler) InstallEnabled() bool {
	return h.startGitHubInstall != nil && h.completeGitHubInstall != nil
}

// SlackDeps groups the Slack use cases so the wiring stays readable. Any nil
// field disables the corresponding endpoint.
type SlackDeps struct {
	Start               *startslack.UseCase
	Complete            *completeslack.UseCase
	Status              *slackstatus.UseCase
	Disconnect          *slackdisconnect.UseCase
	CallbackRedirectURL string
}

// WithSlack returns the handler with the Slack OAuth use cases attached.
func (h *Handler) WithSlack(deps SlackDeps) *Handler {
	h.startSlackOAuth = deps.Start
	h.completeSlackOAuth = deps.Complete
	h.slackStatus = deps.Status
	h.slackDisconnect = deps.Disconnect
	h.slackCallbackRedirectURL = deps.CallbackRedirectURL
	return h
}

// SlackEnabled reports whether the Slack endpoints are wired. Used by the router
// to decide whether to register those routes.
func (h *Handler) SlackEnabled() bool {
	return h.startSlackOAuth != nil && h.completeSlackOAuth != nil
}
