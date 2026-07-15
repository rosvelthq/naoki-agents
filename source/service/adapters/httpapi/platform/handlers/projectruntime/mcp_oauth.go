package projectruntime

import (
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	mcpcomplete "naokiagents/service/core/application/usecases/projects/capabilities/mcpoauth/complete"
	mcpstart "naokiagents/service/core/application/usecases/projects/capabilities/mcpoauth/start"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/di"
)

// StartMcpOAuth begins the MCP OAuth flow and returns the browser redirect
// URL plus the authorization-server host (shown for explicit consent).
func (h *Handler) StartMcpOAuth(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
		return
	}

	uc := di.MustGet[*mcpstart.UseCase](scope)
	resp, err := uc.Execute(r.Context(), mcpstart.Command{
		AccountID:      acct.ID,
		OrganizationID: di.MustGet[input.CurrentOrganization](scope).ID(),
		Name:           r.PathValue("name"),
	})
	if err != nil {
		httputil.WriteError(w, statusFor(err, http.StatusBadRequest), err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, StartMcpOAuthResponse{
		RedirectURL:         resp.RedirectURL,
		AuthorizationServer: resp.AuthorizationServer,
	})
}

// CompleteMcpOAuth finishes the flow: the workbench POSTs code+state with the
// caller's bearer; both the bearer account and the signed state must agree.
func (h *Handler) CompleteMcpOAuth(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
		return
	}

	var req CompleteMcpOAuthRequest
	if err := httputil.DecodeBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Code == "" || req.State == "" {
		httputil.WriteError(w, http.StatusBadRequest, "code and state are required")
		return
	}

	uc := di.MustGet[*mcpcomplete.UseCase](scope)
	resp, err := uc.Execute(r.Context(), mcpcomplete.Command{
		AuthenticatedAccountID: acct.ID,
		Code:                   req.Code,
		State:                  req.State,
	})
	if err != nil {
		// Details stay in logs; the caller only learns it did not work.
		log.Printf("projectruntime: mcp oauth complete failed: %v", err)
		httputil.WriteError(w, http.StatusBadRequest, "oauth exchange failed")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, CompleteMcpOAuthResponse{
		Status:     resp.Status,
		ServerName: resp.ServerName,
	})
}

// RedirectMcpOAuthCallback is the PUBLIC callback the authorization server
// redirects the browser to. It bounces to the workbench callback page,
// preserving code+state — no Bearer is present on this hop.
func (h *Handler) RedirectMcpOAuthCallback(w http.ResponseWriter, r *http.Request) {
	if h.mcpOAuthCallbackRedirectURL == "" {
		httputil.WriteError(w, http.StatusNotImplemented, "mcp oauth callback redirect is not configured")
		return
	}
	target, err := url.Parse(h.mcpOAuthCallbackRedirectURL)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "invalid callback redirect URL")
		return
	}
	target.RawQuery = r.URL.RawQuery
	http.Redirect(w, r, target.String(), http.StatusFound)
}
