package projectmembers

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	removeprojectmember "naokiagents/service/core/application/usecases/projects/resources/members/remove"
)

func (h *Handler) RemoveMember(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	accountID := r.PathValue("accountId")

	_, err := h.removePM.Execute(r.Context(), removeprojectmember.Command{
		ProjectID: projectID,
		AccountID: accountID,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
