package projectruntime

import (
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	mcpinspect "naokiagents/service/core/application/usecases/projects/capabilities/mcp/inspect"
	mcpdelete "naokiagents/service/core/application/usecases/projects/resources/mcpservers/delete"
	mcplink "naokiagents/service/core/application/usecases/projects/resources/mcpservers/link"
	mcplist "naokiagents/service/core/application/usecases/projects/resources/mcpservers/list"
	mcpunlink "naokiagents/service/core/application/usecases/projects/resources/mcpservers/unlink"
	mcpupsert "naokiagents/service/core/application/usecases/projects/resources/mcpservers/upsert"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) ListMcpServers(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*mcplist.UseCase](scope)
	resp, err := uc.Execute(r.Context(), mcplist.Command{
		OrganizationID: di.MustGet[input.CurrentOrganization](scope).ID(),
	})
	if err != nil {
		httputil.WriteError(w, statusFor(err, http.StatusInternalServerError), err.Error())
		return
	}

	out := make([]McpServerDTO, len(resp.Servers))
	for i, s := range resp.Servers {
		projectIDs := s.ProjectIDs
		if projectIDs == nil {
			projectIDs = []string{}
		}
		out[i] = McpServerDTO{
			Name:          s.Name,
			URL:           s.URL,
			Description:   s.Description,
			Enabled:       s.Enabled,
			IsOrgScoped:   s.IsOrgScoped,
			IsAllProjects: s.IsAllProjects,
			Headers:       s.Headers,
			ProjectIDs:    projectIDs,
			Status:        string(s.Status),
		}
	}

	httputil.WriteJSON(w, http.StatusOK, McpServersResponse{Servers: out})
}

func (h *Handler) UpsertMcpServer(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	var req UpsertMcpServerRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	uc := di.MustGet[*mcpupsert.UseCase](scope)
	resp, err := uc.Execute(r.Context(), mcpupsert.Command{
		Name:          r.PathValue("name"),
		URL:           req.URL,
		Description:   req.Description,
		Enabled:       enabled,
		IsOrgScoped:   req.IsOrgScoped,
		IsAllProjects: req.IsAllProjects,
		Headers:       req.Headers,
	})
	if err != nil {
		var reached *billing.ErrLimitReached
		if errors.As(err, &reached) {
			usecasehttperr.WriteUseCaseError(w, err, "upsert mcp server")
			return
		}
		httputil.WriteError(w, statusFor(err, http.StatusBadRequest), err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, UpsertMcpServerResponse{
		Name:          resp.Name,
		URL:           resp.URL,
		Enabled:       resp.Enabled,
		IsOrgScoped:   resp.IsOrgScoped,
		IsAllProjects: resp.IsAllProjects,
	})
}

func (h *Handler) DeleteMcpServer(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*mcpdelete.UseCase](scope)
	if _, err := uc.Execute(r.Context(), mcpdelete.Command{
		Name: r.PathValue("name"),
	}); err != nil {
		httputil.WriteError(w, statusFor(err, http.StatusInternalServerError), err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) LinkMcpServer(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*mcplink.UseCase](scope)
	if _, err := uc.Execute(r.Context(), mcplink.Command{
		ProjectID: r.PathValue("projectId"),
		Name:      r.PathValue("name"),
	}); err != nil {
		httputil.WriteError(w, statusFor(err, http.StatusBadRequest), err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) UnlinkMcpServer(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*mcpunlink.UseCase](scope)
	if _, err := uc.Execute(r.Context(), mcpunlink.Command{
		ProjectID: r.PathValue("projectId"),
		Name:      r.PathValue("name"),
	}); err != nil {
		httputil.WriteError(w, statusFor(err, http.StatusInternalServerError), err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) InspectMcpServer(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*mcpinspect.UseCase](scope)
	resp, err := uc.Execute(r.Context(), mcpinspect.Command{
		OrganizationID: di.MustGet[input.CurrentOrganization](scope).ID(),
		Name:           r.PathValue("name"),
	})
	if err != nil {
		httputil.WriteError(w, statusFor(err, http.StatusInternalServerError), err.Error())
		return
	}

	tools := make([]McpToolDTO, len(resp.Tools))
	for i, t := range resp.Tools {
		tools[i] = McpToolDTO{Name: t.Name, Description: t.Description}
	}

	httputil.WriteJSON(w, http.StatusOK, InspectMcpServerResponse{
		Reachable: resp.Reachable,
		Status:    resp.Status,
		Tools:     tools,
		Error:     resp.Error,
	})
}
