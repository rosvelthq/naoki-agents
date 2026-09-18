package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	gitsyncenqueue "naokiagents/service/core/application/usecases/tickets/capabilities/gitsync/enqueue"
	"naokiagents/service/infrastructure/di"
)

// EnqueueGitSync queues GIT_SYNC_BASE (boot → merge base → close) for a ticket.
// Optional manual endpoint; Publish and exec behind auto-enqueue without CTA.
func (h *Handler) EnqueueGitSync(w http.ResponseWriter, r *http.Request) {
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

	uc := di.MustGet[*gitsyncenqueue.UseCase](scope)
	resp, err := uc.Execute(r.Context(), gitsyncenqueue.Command{TicketID: id})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "enqueue git sync")
		return
	}
	httputil.WriteJSON(w, http.StatusAccepted, EnqueueGitSyncDTO{
		TicketID: resp.TicketID,
		JobID:    resp.JobID,
		JobKind:  resp.JobKind,
	})
}

type EnqueueGitSyncDTO struct {
	TicketID string `json:"ticket_id"`
	JobID    string `json:"job_id"`
	JobKind  string `json:"job_kind"`
}
