package integrations

import (
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	slackdisconnect "naokiagents/service/core/application/usecases/slack/disconnect"
	completeslack "naokiagents/service/core/application/usecases/slack/oauth/complete"
	startslack "naokiagents/service/core/application/usecases/slack/oauth/start"
	slackstatus "naokiagents/service/core/application/usecases/slack/status"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/di"
)

// StartSlackOAuth signs a fresh state (organization + account + expiry) and
// returns the Slack authorize URL the browser must follow. Org-scoped: the
// header-injected organization is authoritative and bound into the state.
func (h *Handler) StartSlackOAuth(w http.ResponseWriter, r *http.Request) {
	if h.startSlackOAuth == nil {
		httputil.WriteError(w, http.StatusNotImplemented, "slack oauth is not configured")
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
	org := di.MustGet[input.CurrentOrganization](scope)

	var req StartSlackOAuthRequest
	if err := httputil.DecodeBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.OrganizationID != "" && req.OrganizationID != org.ID() {
		httputil.WriteError(w, http.StatusBadRequest, "organization_id does not match X-Organization-Id")
		return
	}

	resp, err := h.startSlackOAuth.Execute(r.Context(), startslack.Command{
		UserID:         acct.ID,
		OrganizationID: org.ID(),
	})
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, StartSlackOAuthResponse{RedirectURL: resp.RedirectURL})
}

// RedirectSlackOAuthCallback bounces Slack's public redirect (no bearer token)
// to the frontend callback page, preserving all query params (code, state).
func (h *Handler) RedirectSlackOAuthCallback(w http.ResponseWriter, r *http.Request) {
	if h.slackCallbackRedirectURL == "" {
		httputil.WriteError(w, http.StatusNotImplemented, "slack oauth callback redirect is not configured")
		return
	}
	target, err := url.Parse(h.slackCallbackRedirectURL)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "invalid callback redirect URL")
		return
	}
	target.RawQuery = r.URL.RawQuery
	http.Redirect(w, r, target.String(), http.StatusFound)
}

// CompleteSlackOAuth finishes the handshake. Not org-scoped: the browser does
// not send X-Organization-Id through this path; the organization is recovered
// from the signed state. Bearer (same user) and state (same user) must agree.
func (h *Handler) CompleteSlackOAuth(w http.ResponseWriter, r *http.Request) {
	if h.completeSlackOAuth == nil {
		httputil.WriteError(w, http.StatusNotImplemented, "slack oauth is not configured")
		return
	}

	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
		return
	}

	var req CompleteSlackOAuthRequest
	if err := httputil.DecodeBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Code == "" || req.State == "" {
		httputil.WriteError(w, http.StatusBadRequest, "code and state are required")
		return
	}

	resp, err := h.completeSlackOAuth.Execute(r.Context(), completeslack.Command{
		Code: req.Code, State: req.State, AuthenticatedUserID: acct.ID,
	})
	if err != nil {
		log.Printf("integrations: slack oauth complete failed: %v", err)
		httputil.WriteError(w, http.StatusBadRequest, "oauth exchange failed")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, CompleteSlackOAuthResponse{
		Status:         "ok",
		TeamName:       resp.TeamName,
		ChannelName:    resp.ChannelName,
		OrganizationID: resp.OrganizationID,
	})
}

// GetSlackStatus reports the org's Slack connection. Org-scoped.
func (h *Handler) GetSlackStatus(w http.ResponseWriter, r *http.Request) {
	if h.slackStatus == nil {
		httputil.WriteError(w, http.StatusNotImplemented, "slack is not configured")
		return
	}
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	org := di.MustGet[input.CurrentOrganization](scope)

	resp, err := h.slackStatus.Execute(r.Context(), slackstatus.Command{OrganizationID: org.ID()})
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	httputil.WriteJSON(w, http.StatusOK, SlackStatusResponse{
		Connected:   resp.Connected,
		TeamName:    resp.TeamName,
		ChannelName: resp.ChannelName,
	})
}

// DisconnectSlack removes the org's Slack connection. Org-scoped, idempotent.
func (h *Handler) DisconnectSlack(w http.ResponseWriter, r *http.Request) {
	if h.slackDisconnect == nil {
		httputil.WriteError(w, http.StatusNotImplemented, "slack is not configured")
		return
	}
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	org := di.MustGet[input.CurrentOrganization](scope)

	if _, err := h.slackDisconnect.Execute(r.Context(), slackdisconnect.Command{OrganizationID: org.ID()}); err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
