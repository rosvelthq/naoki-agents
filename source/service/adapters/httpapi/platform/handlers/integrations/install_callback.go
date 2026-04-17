package integrations

import (
	"log"
	"net/http"
	"net/url"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	completeinstall "naokiagents/service/core/application/usecases/integrations/github/completeinstall"
)

// CompleteGitHubInstall is the post-install callback. GitHub redirects the
// browser here with `state` and `installation_id` query parameters; the user
// must still be authenticated. On success the browser is redirected to a
// neutral status page (workbench/frontend) — never to a tenant-scoped view,
// since installations are global and hidden.
func (h *Handler) CompleteGitHubInstall(w http.ResponseWriter, r *http.Request) {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
		return
	}

	state := r.URL.Query().Get("state")
	externalID := r.URL.Query().Get("installation_id")

	resp, err := h.completeGitHubInstall.Execute(r.Context(), completeinstall.Command{
		State:               state,
		ExternalID:          externalID,
		AuthenticatedUserID: acct.ID,
	})
	if err != nil {
		// Avoid leaking signer/state internals to the browser; details land in logs.
		log.Printf("integrations: github install callback failed: %v", err)
		h.redirectStatus(w, r, "error", "")
		return
	}

	h.redirectStatus(w, r, "ok", resp.AccountLogin)
}

func (h *Handler) redirectStatus(w http.ResponseWriter, r *http.Request, status, accountLogin string) {
	if h.successRedirectURL == "" {
		// No frontend configured — render a minimal text response so smoke tests
		// and curl-based flows can still observe the outcome.
		httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": status, "account": accountLogin})
		return
	}
	target, err := url.Parse(h.successRedirectURL)
	if err != nil {
		httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": status, "account": accountLogin})
		return
	}
	q := target.Query()
	q.Set("status", status)
	if accountLogin != "" {
		q.Set("account", accountLogin)
	}
	target.RawQuery = q.Encode()
	http.Redirect(w, r, target.String(), http.StatusSeeOther)
}
