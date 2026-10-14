package sessions

import (
	"net/http"
	"strconv"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	listsessions "naokiagents/service/core/application/usecases/tickets/resources/sessions/list"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) ListSessions(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*listsessions.UseCase](scope)
	accountID, ok := accountIDOrError(w, h, r)
	if !ok {
		return
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	resp, err := uc.Execute(r.Context(), listsessions.Command{
		AccountID: accountID,
		ProjectID: r.PathValue("projectId"),
		Offset:    offset,
		Limit:     limit,
	})
	if err != nil {
		writeSessionError(w, err)
		return
	}
	items := make([]SessionDTO, 0, len(resp.Items))
	for _, it := range resp.Items {
		var forkedFrom *SessionForkedFromDTO
		if it.ForkedFrom != nil {
			forkedFrom = forkedFromDTO(it.ForkedFrom.TicketID, it.ForkedFrom.Name, it.ForkedFrom.TurnID)
		}
		items = append(items, SessionDTO{
			ID:         it.ID,
			Name:       it.Name,
			Status:     it.Status,
			Substatus:  it.Substatus,
			Kind:       "INTERACTIVE",
			TurnCount:  it.TurnCount,
			ForkedFrom: forkedFrom,
			Origin:     originDTO(it.Origin),
			UpdatedAt:  it.UpdatedAt,
		})
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": resp.Total})
}
