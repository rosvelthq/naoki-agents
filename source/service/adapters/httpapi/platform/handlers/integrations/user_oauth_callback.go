package integrations

import (
	"errors"
	"io"
	"log"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	completeuseroauth "naokiagents/service/core/application/usecases/integrations/github/completeuseroauth"
)

// CompleteGitHubUserOAuth finishes the OAuth handshake. GitHub redirects the
// browser to the workbench's `/integrations/github/oauth/callback` page,
// which POSTs `code`+`state` here with the caller's bearer token. Both the
// bearer (same Naoki user) and the signed state (same user, unexpired) must
// agree — neither alone is sufficient to bind a GitHub identity.
//
// The handler is not org-scoped: the browser never sends X-Organization-Id
// through this path, and the organization is recovered from the signed
// state.
func (h *Handler) CompleteGitHubUserOAuth(w http.ResponseWriter, r *http.Request) {
	if h.completeUserOAuth == nil {
		httputil.WriteError(w, http.StatusNotImplemented, "github user oauth is not configured")
		return
	}
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
		return
	}

	var req CompleteGitHubUserOAuthRequest
	if err := httputil.DecodeBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Code == "" || req.State == "" {
		httputil.WriteError(w, http.StatusBadRequest, "code and state are required")
		return
	}

	resp, err := h.completeUserOAuth.Execute(r.Context(), completeuseroauth.Command{
		Code: req.Code, State: req.State, AuthenticatedUserID: acct.ID,
	})
	if err != nil {
		// Failure details stay in logs; the caller only learns it did not work.
		log.Printf("integrations: github user oauth complete failed: %v", err)
		httputil.WriteError(w, http.StatusBadRequest, "oauth exchange failed")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, CompleteGitHubUserOAuthResponse{
		Status:         "ok",
		Login:          resp.Login,
		OrganizationID: resp.OrganizationID,
	})
}
