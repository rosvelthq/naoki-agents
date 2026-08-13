package supabaseintegrations

import (
	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	discover "naokiagents/service/core/application/usecases/projects/capabilities/supabaseprojects/discover"
	link "naokiagents/service/core/application/usecases/projects/resources/integrationresources/link"
	listlinks "naokiagents/service/core/application/usecases/projects/resources/integrationresources/list"
	references "naokiagents/service/core/application/usecases/projects/resources/integrationresources/listreferences"
	rename "naokiagents/service/core/application/usecases/projects/resources/integrationresources/rename"
	unlink "naokiagents/service/core/application/usecases/projects/resources/integrationresources/unlink"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/di"
	"net/http"
)

func (h *Handler) Discover(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	org := di.MustGet[input.CurrentOrganization](scope)
	resp, err := h.discover.Execute(r.Context(), discover.Command{OrganizationID: org.ID(), ConnectionID: r.PathValue("connectionId")})
	if err != nil {
		httputil.WriteError(w, 502, err.Error())
		return
	}
	httputil.WriteJSON(w, 200, map[string]any{"organizations": resp.Organizations, "projects": resp.Projects})
}
func (h *Handler) Link(w http.ResponseWriter, r *http.Request) {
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
	var req linkRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, 400, err.Error())
		return
	}
	resp, err := h.link.Execute(r.Context(), link.Command{OrganizationID: org.ID(), ProjectID: r.PathValue("projectId"), AccountID: acct.ID, ConnectionID: req.ConnectionID, Slug: req.Slug, RemoteProjectID: req.RemoteProjectID})
	if err != nil {
		httputil.WriteError(w, 400, err.Error())
		return
	}
	httputil.WriteJSON(w, 201, resp.Link)
}
func (h *Handler) ListLinks(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	org := di.MustGet[input.CurrentOrganization](scope)
	resp, err := h.listLinks.Execute(r.Context(), listlinks.Command{OrganizationID: org.ID(), ProjectID: r.PathValue("projectId")})
	if err != nil {
		httputil.WriteError(w, 500, err.Error())
		return
	}
	httputil.WriteJSON(w, 200, map[string]any{"integrations": resp.Links})
}
func (h *Handler) Unlink(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	org := di.MustGet[input.CurrentOrganization](scope)
	_, err = h.unlink.Execute(r.Context(), unlink.Command{OrganizationID: org.ID(), ProjectID: r.PathValue("projectId"), ResourceID: r.PathValue("resourceId")})
	if err != nil {
		httputil.WriteError(w, 409, err.Error())
		return
	}
	w.WriteHeader(204)
}
func (h *Handler) Rename(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	org := di.MustGet[input.CurrentOrganization](scope)
	var req renameRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, 400, err.Error())
		return
	}
	resp, err := h.rename.Execute(r.Context(), rename.Command{OrganizationID: org.ID(), ProjectID: r.PathValue("projectId"), ResourceID: r.PathValue("resourceId"), Slug: req.Slug})
	if err != nil {
		httputil.WriteError(w, 409, err.Error())
		return
	}
	httputil.WriteJSON(w, 200, resp)
}
func (h *Handler) References(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	org := di.MustGet[input.CurrentOrganization](scope)
	resp, err := h.references.Execute(r.Context(), references.Command{OrganizationID: org.ID(), ProjectID: r.PathValue("projectId"), TicketID: r.URL.Query().Get("ticket_id")})
	if err != nil {
		httputil.WriteError(w, 500, err.Error())
		return
	}
	httputil.WriteJSON(w, 200, map[string]any{"references": resp.References})
}
