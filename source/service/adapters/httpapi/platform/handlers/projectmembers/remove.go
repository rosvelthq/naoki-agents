package projectmembers

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	removeprojectmember "naokiagents/service/core/application/usecases/projects/resources/members/remove"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) RemoveMember(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*removeprojectmember.UseCase](scope)
	projectID := r.PathValue("projectId")
	accountID := r.PathValue("accountId")

	_, err = uc.Execute(r.Context(), removeprojectmember.Command{
		ProjectID: projectID,
		AccountID: accountID,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
