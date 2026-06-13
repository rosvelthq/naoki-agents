package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	listtrackers "naokiagents/service/core/application/usecases/tickets/resources/trackers/list"
)

func (h *Handler) ListTrackers(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	offset, limit := httputil.PaginationFromRequest(r)

	resp, err := h.listTrackers.Execute(r.Context(), listtrackers.Command{
		OrganizationID: h.organizationID(r),
		ProjectID:      projectID,
		Offset:         offset,
		Limit:          limit,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	items := make([]TrackerDTO, len(resp.Items))
	for i, t := range resp.Items {
		items[i] = TrackerDTO{
			ID:          t.ID,
			Name:        t.Name,
			Alias:       t.Alias,
			Integration: t.Integration,
		}
	}
	httputil.WriteJSON(w, http.StatusOK, httputil.Chunk[TrackerDTO]{
		Offset: offset,
		Limit:  limit,
		Total:  resp.Total,
		Items:  items,
	})
}
