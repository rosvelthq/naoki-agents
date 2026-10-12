package tickets

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	updateticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/update"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) UpdateTicket(w http.ResponseWriter, r *http.Request) {
	projectID, err := h.projectIDByTicket(r, r.PathValue("ticketId"))
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "ticket not found")
		return
	}
	if h.forbid(w, r, projectID, "tickets", "update") {
		return
	}

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*updateticket.UseCase](scope)
	id := r.PathValue("ticketId")

	var req UpdateTicketRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	dueDate, clearDueDate, err := parseDueDate(req.DueDate)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	resp, err := uc.Execute(r.Context(), updateticket.Command{
		TicketID:        id,
		Name:            req.Name,
		Description:     req.Description,
		Priority:        req.Priority,
		AssignedAgentID: req.AssignedAgentID,
		DueDate:         dueDate,
		ClearDueDate:    clearDueDate,
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "update ticket")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, ticketSummaryFromUpdate(resp))
}

func ticketSummaryFromUpdate(resp updateticket.Response) TicketSummaryDTO {
	return TicketSummaryDTO{
		ID:              resp.ID,
		Name:            resp.Name,
		Status:          resp.Status,
		Substatus:       resp.Substatus,
		Agentic:         AgenticString(resp.Agentic),
		Priority:        resp.Priority,
		Confidence:      resp.Confidence,
		Effort:          EffortString(resp.Effort),
		AssignedAgentID: resp.AssignedAgentID,
		DueDate:         resp.DueDate,
	}
}

// parseDueDate reads the three states of dueDate: absent (nil, false), null
// (nil, true) and an RFC 3339 timestamp.
func parseDueDate(raw json.RawMessage) (*time.Time, bool, error) {
	if len(raw) == 0 {
		return nil, false, nil
	}
	if string(raw) == "null" {
		return nil, true, nil
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return nil, false, errors.New("dueDate must be an RFC 3339 timestamp or null")
	}
	due, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return nil, false, errors.New("dueDate must be an RFC 3339 timestamp or null")
	}
	return &due, false, nil
}
