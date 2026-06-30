package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	listtrackers "naokiagents/service/core/application/usecases/tickets/resources/trackers/list"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) ListTrackers(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	org := di.Resolve[input.CurrentOrganization](scope)
	uc := di.Resolve[*listtrackers.UseCase](scope)
	projectID := r.PathValue("projectId")
	offset, limit := httputil.PaginationFromRequest(r)

	resp, err := uc.Execute(r.Context(), listtrackers.Command{
		ProjectID: projectID,
		Offset:    offset,
		Limit:     limit,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	items := make([]TrackerDTO, len(resp.Items))
	for i, t := range resp.Items {
		items[i] = TrackerDTO{
			ID:             t.ID,
			OrganizationID: org.ID(),
			Name:           t.Name,
			Alias:          t.Alias,
			Integration:    t.Integration,
		}
	}

	httputil.WriteJSON(w, http.StatusOK, httputil.Chunk[TrackerDTO]{
		Offset: offset,
		Limit:  limit,
		Total:  resp.Total,
		Items:  items,
	})
}
