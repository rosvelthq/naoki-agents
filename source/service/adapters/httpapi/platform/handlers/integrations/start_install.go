package integrations

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	start "naokiagents/service/core/application/usecases/vcs/capabilities/installations/start"
)

// StartGitHubInstall produces a signed `state` and returns the GitHub App
// install URL the browser must follow. The caller must be authenticated;
// no organization membership is required (installations are global).
func (h *Handler) StartGitHubInstall(w http.ResponseWriter, r *http.Request) {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
		return
	}

	resp, err := h.startGitHubInstall.Execute(r.Context(), start.Command{
		UserID: acct.ID,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, StartGitHubInstallResponse{RedirectURL: resp.RedirectURL})
}
