package catalog

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	createdirective "naokiagents/service/core/application/usecases/organizations/resources/directives/create"
	deletedirective "naokiagents/service/core/application/usecases/organizations/resources/directives/delete"
	getdirective "naokiagents/service/core/application/usecases/organizations/resources/directives/get"
	listdirectives "naokiagents/service/core/application/usecases/organizations/resources/directives/list"
	updatedirective "naokiagents/service/core/application/usecases/organizations/resources/directives/update"
)

func (h *Handler) ListDirectives(w http.ResponseWriter, r *http.Request) {
	resp, err := h.listDirectives.Execute(r.Context(), listdirectives.Command{OrganizationID: h.organizationID(r)})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "list directives")
		return
	}
	items := make([]DirectiveDTO, len(resp.Directives))
	for i, d := range resp.Directives {
		items[i] = toDirectiveDTO(d)
	}
	httputil.WriteJSON(w, http.StatusOK, ListDirectivesResponse{Directives: items})
}

func (h *Handler) GetDirective(w http.ResponseWriter, r *http.Request) {
	resp, err := h.getDirective.Execute(r.Context(), getdirective.Command{
		OrganizationID: h.organizationID(r),
		DirectiveID:    r.PathValue("directiveId"),
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "get directive")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toDirectiveDTO(resp.Directive))
}

func (h *Handler) CreateDirective(w http.ResponseWriter, r *http.Request) {
	var req CreateDirectiveRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	resp, err := h.createDirective.Execute(r.Context(), createdirective.Command{
		OrganizationID: h.organizationID(r),
		Kind:           parseDirectiveKind(req.Kind),
		Name:           req.Name,
		Description:    req.Description,
		Content:        req.Content,
		Rel:            relFromDTO(req.Rel),
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "create directive")
		return
	}
	httputil.WriteJSON(w, http.StatusCreated, toDirectiveDTO(resp.Directive))
}

func (h *Handler) UpdateDirective(w http.ResponseWriter, r *http.Request) {
	var req UpdateDirectiveRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	cmd := updatedirective.Command{
		OrganizationID: h.organizationID(r),
		DirectiveID:    r.PathValue("directiveId"),
		Name:           req.Name,
		Description:    req.Description,
		Content:        req.Content,
	}
	if req.Kind != nil {
		k := parseDirectiveKind(*req.Kind)
		cmd.Kind = &k
	}
	if req.Rel != nil {
		rel := relFromDTO(*req.Rel)
		cmd.Rel = &rel
	}
	resp, err := h.updateDirective.Execute(r.Context(), cmd)
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "update directive")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toDirectiveDTO(resp.Directive))
}

func (h *Handler) DeleteDirective(w http.ResponseWriter, r *http.Request) {
	_, err := h.deleteDirective.Execute(r.Context(), deletedirective.Command{
		OrganizationID: h.organizationID(r),
		DirectiveID:    r.PathValue("directiveId"),
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "delete directive")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
