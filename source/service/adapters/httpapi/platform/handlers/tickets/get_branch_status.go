package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	branchstatus "naokiagents/service/core/application/usecases/tickets/capabilities/branchstatus/get"
	"naokiagents/service/infrastructure/di"
)

// GetBranchStatus returns live ahead/behind and conflict state for a ticket's
// open pull requests. Provider failures omit only their affected repository.
func (h *Handler) GetBranchStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("ticketId")
	projectID, err := h.projectIDByTicket(r, id)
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
	uc, err := di.Get[*branchstatus.UseCase](scope)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "branch status is not available")
		return
	}
	resp, err := uc.Execute(r.Context(), branchstatus.Command{TicketID: id})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "ticket branch status")
		return
	}
	repos := make([]BranchStatusRepositoryDTO, 0, len(resp.Repos))
	for _, repo := range resp.Repos {
		repos = append(repos, BranchStatusRepositoryDTO{
			RepoKey: repo.RepoKey, BaseBranch: repo.BaseBranch, HeadBranch: repo.HeadBranch,
			Behind: repo.Behind, Ahead: repo.Ahead, Conflict: repo.Conflict, PullRequestNumber: repo.PullRequestNumber,
		})
	}
	httputil.WriteJSON(w, http.StatusOK, BranchStatusDTO{TicketID: resp.TicketID, Repos: repos})
}
