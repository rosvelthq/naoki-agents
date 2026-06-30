package integrations

import (
	"errors"
	"io"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	start "naokiagents/service/core/application/usecases/vcs/capabilities/oauth/start"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/di"
)

// StartGitHubUserOAuth signs a fresh state (organization + account + expiry) and
// returns the GitHub OAuth authorize URL the browser must follow. The caller
// must be authenticated; the organization header is expected here because
// the OAuth state is organization-bound per plan 07.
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

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	org := di.Resolve[input.CurrentOrganization](scope)

	var req StartGitHubUserOAuthRequest
	if err := httputil.DecodeBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	// The header-injected org ID is authoritative. The body field is accepted
	// only as a sanity check against client/UI drift.
	if req.OrganizationID != "" && req.OrganizationID != org.ID() {
		httputil.WriteError(w, http.StatusBadRequest, "organization_id does not match X-Organization-Id")
		return
	}

	resp, err := h.startUserOAuth.Execute(r.Context(), start.Command{
		UserID:         acct.ID,
		OrganizationID: org.ID(),
	})
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, StartGitHubUserOAuthResponse{RedirectURL: resp.RedirectURL})
}
