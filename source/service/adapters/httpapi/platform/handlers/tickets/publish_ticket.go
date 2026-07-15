package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	publishticket "naokiagents/service/core/application/usecases/tickets/capabilities/publishticket"
	"naokiagents/service/infrastructure/di"
)

// PublishTicket squash-merges the ticket's open pull request(s) and moves the
// ticket to DONE. Manual counterpart to code-review auto-merge.
func (h *Handler) PublishTicket(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("ticketId")
	projectID, err := h.projectIDByTicket(r, id)
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "ticket not found")
		return
	}
	if h.forbid(w, r, projectID, "tickets", "transition") {
		return
	}

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*publishticket.UseCase](scope)
	resp, err := uc.Execute(r.Context(), publishticket.Command{TicketID: id})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "publish ticket")
		return
	}

	mergedPRs := resp.MergedPRs
	if mergedPRs == nil {
		mergedPRs = []int{}
	}
	httputil.WriteJSON(w, http.StatusOK, PublishTicketDTO{
		TicketID:    resp.TicketID,
		MergedPRs:   mergedPRs,
		MovedToDone: resp.MovedToDone,
	})
}
