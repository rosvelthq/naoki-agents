package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	listisstrackers "naokiagents/service/core/application/usecases/projects/trackers/list"
)

func (h *Handler) ListIssTrackers(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	resp, err := h.listTrackers.Execute(r.Context(), listisstrackers.Command{
		AccountID:   h.accountID(r),
		ProjectName: name,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toListTrackersResponse(resp))
}
