package projects

import (
	"net/http"
	"strings"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	listdirectives "naokiagents/service/core/application/usecases/projects/directives/list"
	"naokiagents/service/core/domain/project"
)

func (h *Handler) ListDirectives(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	offset, limit := httputil.PaginationFromRequest(r)

	cmd := listdirectives.Command{
		OrganizationID: h.organizationID(r),
		ProjectID:      projectID,
		Offset:         offset,
		Limit:          limit,
	}
	if kind := r.URL.Query().Get("kind"); kind != "" {
		k := project.DirectiveKind(strings.ToUpper(kind))
		cmd.Kind = &k
	}

	resp, err := h.listDirectives.Execute(r.Context(), cmd)
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, err.Error())
		return
	}

	items := make([]DirectiveDTOOut, len(resp.Directives))
	for i, d := range resp.Directives {
		items[i] = DirectiveDTOOut{ID: d.ID, Kind: d.Kind, Name: d.Name, Content: d.Content}
	}
	httputil.WriteJSON(w, http.StatusOK, httputil.Chunk[DirectiveDTOOut]{
		Offset: offset,
		Limit:  limit,
		Total:  resp.Total,
		Items:  items,
	})
}
