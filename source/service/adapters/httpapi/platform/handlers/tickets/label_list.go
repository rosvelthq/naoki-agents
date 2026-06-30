package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	listlabels "naokiagents/service/core/application/usecases/tickets/resources/labels/list"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) ListLabels(w http.ResponseWriter, r *http.Request) {
	projectID, err := h.projectIDByTicket(r, r.PathValue("ticketId"))
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "ticket not found")
		return
	}
	if h.forbid(w, r, projectID, "tickets", "read") {
		return
	}

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*listlabels.UseCase](scope)
	id := r.PathValue("ticketId")
	offset, limit := httputil.PaginationFromRequest(r)

	resp, err := uc.Execute(r.Context(), listlabels.Command{
		TicketID: id,
		Offset:   offset,
		Limit:    limit,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	items := make([]LabelDTO, len(resp.Items))
	for i, l := range resp.Items {
		items[i] = LabelDTO{Label: l.Label}
	}

	httputil.WriteJSON(w, http.StatusOK, httputil.Chunk[LabelDTO]{
		Offset: offset,
		Limit:  limit,
		Total:  resp.Total,
		Items:  items,
	})
}
