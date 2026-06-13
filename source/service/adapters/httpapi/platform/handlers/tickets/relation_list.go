package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	listrelations "naokiagents/service/core/application/usecases/tickets/resources/relations/list"
)

func (h *Handler) ListRelations(w http.ResponseWriter, r *http.Request) {
	projectID, err := h.projectIDByTicket(r, r.PathValue("ticketId"))
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "ticket not found")
		return
	}
	if h.forbid(w, r, projectID, "tickets", "read") {
		return
	}
	id := r.PathValue("ticketId")
	offset, limit := httputil.PaginationFromRequest(r)

	resp, err := h.listRelations.Execute(r.Context(), listrelations.Command{
		OrganizationID: h.organizationID(r),
		TicketID:       id,
		Offset:         offset,
		Limit:          limit,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	items := make([]RelationDTO, len(resp.Items))
	for i, rel := range resp.Items {
		items[i] = RelationDTO{
			ID:           rel.ID,
			FromTicketID: rel.FromTicketID,
			ToTicketID:   rel.ToTicketID,
			Type:         rel.Type,
		}
	}
	httputil.WriteJSON(w, http.StatusOK, httputil.Chunk[RelationDTO]{
		Offset: offset,
		Limit:  limit,
		Total:  resp.Total,
		Items:  items,
	})
}
