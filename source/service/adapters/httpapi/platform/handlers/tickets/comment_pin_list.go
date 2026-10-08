package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	listpins "naokiagents/service/core/application/usecases/tickets/resources/commentpins/list"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) ListCommentPins(w http.ResponseWriter, r *http.Request) {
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

	uc := di.MustGet[*listpins.UseCase](scope)
	offset, limit := httputil.PaginationFromRequest(r)

	resp, err := uc.Execute(r.Context(), listpins.Command{
		TicketID: r.PathValue("ticketId"),
		Offset:   offset,
		Limit:    limit,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	items := make([]CommentPinDTO, len(resp.Items))
	for i, p := range resp.Items {
		dto := CommentPinDTO{
			ID:        p.ID,
			TicketID:  p.TicketID,
			Route:     p.Route,
			Endpoint:  p.Endpoint,
			Context:   p.Context,
			Selector:  p.Selector,
			Label:     p.Label,
			AnchorX:   p.AnchorX,
			AnchorY:   p.AnchorY,
			PageX:     p.PageX,
			PageY:     p.PageY,
			Resolved:  p.Resolved,
			CreatedBy: p.CreatedBy,
			CreatedAt: p.CreatedAt,
			Messages:  make([]CommentPinMessageDTO, 0, len(p.Messages)),
		}
		for _, m := range p.Messages {
			dto.Messages = append(dto.Messages, CommentPinMessageDTO{
				ID:        m.ID,
				Text:      m.Text,
				CreatedBy: m.CreatedBy,
				CreatedAt: m.CreatedAt,
			})
		}
		items[i] = dto
	}

	httputil.WriteJSON(w, http.StatusOK, httputil.Chunk[CommentPinDTO]{
		Offset: offset,
		Limit:  limit,
		Total:  resp.Total,
		Items:  items,
	})
}
