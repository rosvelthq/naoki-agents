package naokifiles

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	promote "naokiagents/service/core/application/usecases/vcs/capabilities/naokifile/promote"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) Promote(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	oid, ok := orgID(r)
	if !ok {
		requestscope.WriteMissingScope(w)
		return
	}
	acct, _ := authctx.AccountFromContext(r.Context())
	accountID := ""
	if acct != nil {
		accountID = acct.ID
	}
	uc := di.MustGet[*promote.UseCase](scope)
	resp, err := uc.Execute(r.Context(), promote.Command{
		OrganizationID:       oid,
		ProjectID:            r.PathValue("projectId"),
		RepositoryID:         r.PathValue("repositoryId"),
		RevisionID:           r.PathValue("revisionId"),
		RequestedByAccountID: accountID,
	})
	if err != nil {
		if promote.IsNotReady(err) {
			httputil.WriteError(w, http.StatusConflict, err.Error())
			return
		}
		writeErr(w, err, http.StatusBadRequest)
		return
	}
	body := promotionDTO(resp.Promotion)
	if resp.ReviewTrackerID != "" {
		body["review_tracker_id"] = resp.ReviewTrackerID
	}
	if resp.ReviewTicketError != "" {
		// The pull request is open; only the review ticket is missing. Report it
		// alongside the success instead of failing the whole publish.
		body["review_ticket_error"] = resp.ReviewTicketError
	}
	httputil.WriteJSON(w, http.StatusAccepted, body)
}
