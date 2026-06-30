package integrations

import (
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
