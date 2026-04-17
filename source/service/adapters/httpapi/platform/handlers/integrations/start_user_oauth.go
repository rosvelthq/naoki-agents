package integrations

import (
	"errors"
	"io"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	startuseroauth "naokiagents/service/core/application/usecases/integrations/github/startuseroauth"
)

// StartGitHubUserOAuth signs a fresh state (tenant + account + expiry) and
// returns the GitHub OAuth authorize URL the browser must follow. The caller
// must be authenticated; the organization header is expected here because
// the OAuth state is tenant-bound per plan 07.
func (h *Handler) StartGitHubUserOAuth(w http.ResponseWriter, r *http.Request) {
	if h.startUserOAuth == nil {
		httputil.WriteError(w, http.StatusNotImplemented, "github user oauth is not configured")
		return
	}
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
		return
	}
	orgID, ok := authctx.OrganizationIDFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusBadRequest, "missing organization context")
		return
	}

	var req StartGitHubUserOAuthRequest
	if err := httputil.DecodeBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	// The header-injected orgID is authoritative. The body field is accepted
	// only as a sanity check against client/UI drift.
	if req.OrganizationID != "" && req.OrganizationID != orgID {
		httputil.WriteError(w, http.StatusBadRequest, "organization_id does not match X-Organization-Id")
		return
	}

	resp, err := h.startUserOAuth.Execute(r.Context(), startuseroauth.Command{
		UserID: acct.ID, OrganizationID: orgID,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	httputil.WriteJSON(w, http.StatusOK, StartGitHubUserOAuthResponse{RedirectURL: resp.RedirectURL})
}
