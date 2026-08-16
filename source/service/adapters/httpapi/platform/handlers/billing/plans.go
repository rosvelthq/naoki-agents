package billing

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	listplans "naokiagents/service/core/application/usecases/billing/resources/plans/list"
)

func (h *Handler) ListPlans(w http.ResponseWriter, r *http.Request) {
	if h.listPlans == nil {
		httputil.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	resp, err := h.listPlans.Execute(r.Context(), listplans.Command{})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "list billing plans")
		return
	}
	out := make([]planDTO, 0, len(resp.Plans))
	for _, p := range resp.Plans {
		out = append(out, toPlanDTO(p))
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"plans": out})
}
