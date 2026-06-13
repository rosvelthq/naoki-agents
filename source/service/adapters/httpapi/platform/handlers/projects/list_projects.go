package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	listprojects "naokiagents/service/core/application/usecases/projects/resources/projects/list"
)

func (h *Handler) ListProjects(w http.ResponseWriter, r *http.Request) {
	offset, limit := httputil.PaginationFromRequest(r)

	resp, err := h.listProjects.Execute(r.Context(), listprojects.Command{
		OrganizationID: h.organizationID(r),
		Offset:         offset,
		Limit:          limit,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	items := make([]ProjectSummaryDTO, len(resp.Items))
	for i, it := range resp.Items {
		items[i] = ProjectSummaryDTO{
			ID:           it.ID,
			Name:         it.Name,
			Repositories: it.Repositories,
		}
	}
	httputil.WriteJSON(w, http.StatusOK, httputil.Chunk[ProjectSummaryDTO]{
		Offset: offset,
		Limit:  limit,
		Total:  resp.Total,
		Items:  items,
	})
}
