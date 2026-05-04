package integrations

import (
	"net/http"
	"net/url"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
)

// RedirectGitHubOAuthCallback handles GET /v1/integrations/github/oauth/callback.
//
// GitHub redirects the browser here after the user authorises the OAuth app.
// If the GitHub App's callback URL is pointed at the API instead of the
// frontend, this handler bounces the request to the correct frontend URL,
// preserving all query parameters (code, state, installation_id, etc.).
//
// This route is PUBLIC — GitHub's redirect does not carry a Bearer token.
func (h *Handler) RedirectGitHubOAuthCallback(w http.ResponseWriter, r *http.Request) {
	if h.oauthCallbackRedirectURL == "" {
		httputil.WriteError(w, http.StatusNotImplemented, "oauth callback redirect is not configured")
		return
	}

	target, err := url.Parse(h.oauthCallbackRedirectURL)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "invalid callback redirect URL")
		return
	}

	// Preserve all query params from GitHub's redirect.
	target.RawQuery = r.URL.RawQuery

	http.Redirect(w, r, target.String(), http.StatusFound)
}
