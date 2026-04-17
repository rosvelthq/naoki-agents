package integrations

import (
	"errors"
	"io"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	startinstall "naokiagents/service/core/application/usecases/integrations/github/startinstall"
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

	var req StartGitHubInstallRequest
	if err := httputil.DecodeBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	resp, err := h.startGitHubInstall.Execute(r.Context(), startinstall.Command{
		UserID:                   acct.ID,
		InitiatingOrganizationID: req.InitiatingOrganizationID,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, StartGitHubInstallResponse{RedirectURL: resp.RedirectURL})
}
