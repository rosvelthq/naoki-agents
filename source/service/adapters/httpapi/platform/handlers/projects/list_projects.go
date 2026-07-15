package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	listprojects "naokiagents/service/core/application/usecases/projects/resources/projects/list"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) ListProjects(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	org := di.MustGet[input.CurrentOrganization](scope)
	uc := di.MustGet[*listprojects.UseCase](scope)
	offset, limit := httputil.PaginationFromRequest(r)

	resp, err := uc.Execute(r.Context(), listprojects.Command{
		Offset: offset,
		Limit:  limit,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	items := make([]ProjectSummaryDTO, len(resp.Items))
	for i, it := range resp.Items {
		items[i] = ProjectSummaryDTO{
			ID:             it.ID,
			OrganizationID: org.ID(),
			Name:           it.Name,
			Repositories:   it.Repositories,
		}
	}

	httputil.WriteJSON(w, http.StatusOK, httputil.Chunk[ProjectSummaryDTO]{
		Offset: offset,
		Limit:  limit,
		Total:  resp.Total,
		Items:  items,
	})
}
