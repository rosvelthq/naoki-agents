package supabaseintegrations

import (
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	complete "naokiagents/service/core/application/usecases/organizations/capabilities/supabaseconnections/complete"
	start "naokiagents/service/core/application/usecases/organizations/capabilities/supabaseconnections/start"
	disconnect "naokiagents/service/core/application/usecases/organizations/resources/supabaseconnections/disconnect"
	listconnections "naokiagents/service/core/application/usecases/organizations/resources/supabaseconnections/list"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) Start(w http.ResponseWriter, r *http.Request) {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, 401, "missing account context")
		return
	}
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	org := di.MustGet[input.CurrentOrganization](scope)
	var req struct {
		ConnectionID string `json:"connection_id"`
		ReturnPath   string `json:"return_path"`
	}
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, 400, err.Error())
		return
	}
	resp, err := h.start.Execute(r.Context(), start.Command{OrganizationID: org.ID(), AccountID: acct.ID, ConnectionID: req.ConnectionID, ReturnPath: req.ReturnPath})
	if err != nil {
		httputil.WriteError(w, 400, err.Error())
		return
	}
	httputil.WriteJSON(w, 200, map[string]string{"redirect_url": resp.RedirectURL})
}
func (h *Handler) RedirectCallback(w http.ResponseWriter, r *http.Request) {
	if h.callbackRedirectURL == "" {
		httputil.WriteError(w, 501, "supabase oauth callback is not configured")
		return
	}
	target, err := url.Parse(h.callbackRedirectURL)
	if err != nil {
		httputil.WriteError(w, 500, "invalid callback redirect url")
		return
	}
	target.RawQuery = r.URL.RawQuery
	http.Redirect(w, r, target.String(), http.StatusFound)
}
func (h *Handler) Complete(w http.ResponseWriter, r *http.Request) {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, 401, "missing account context")
		return
	}
	var req completeRequest
	if err := httputil.DecodeBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		httputil.WriteError(w, 400, err.Error())
		return
	}
	resp, err := h.complete.Execute(r.Context(), complete.Command{AccountID: acct.ID, Code: req.Code, State: req.State})
	if err != nil {
		log.Printf("supabase oauth complete: %v", err)
		httputil.WriteError(w, 400, "supabase oauth exchange failed")
		return
	}
	httputil.WriteJSON(w, 200, map[string]any{"connection": resp.Connection, "organization_id": resp.OrganizationID, "return_path": resp.ReturnPath})
}
func (h *Handler) ListConnections(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	org := di.MustGet[input.CurrentOrganization](scope)
	resp, err := h.listConnections.Execute(r.Context(), listconnections.Command{OrganizationID: org.ID()})
	if err != nil {
		httputil.WriteError(w, 500, err.Error())
		return
	}
	httputil.WriteJSON(w, 200, map[string]any{"connections": resp.Connections})
}
func (h *Handler) Disconnect(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	org := di.MustGet[input.CurrentOrganization](scope)
	_, err = h.disconnect.Execute(r.Context(), disconnect.Command{OrganizationID: org.ID(), ConnectionID: r.PathValue("connectionId")})
	if err != nil {
		httputil.WriteError(w, 409, err.Error())
		return
	}
	w.WriteHeader(204)
}
