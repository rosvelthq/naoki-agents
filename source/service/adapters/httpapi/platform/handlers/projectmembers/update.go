package projectmembers

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	updateprojectmember "naokiagents/service/core/application/usecases/projects/resources/members/update"
)

func (h *Handler) UpdateMember(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	accountID := r.PathValue("accountId")

	var req UpdateMemberRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	resp, err := h.updatePM.Execute(r.Context(), updateprojectmember.Command{
		ProjectID: projectID,
		AccountID: accountID,
		RoleName:  req.RoleName,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toMemberDTO(resp.Member))
}
