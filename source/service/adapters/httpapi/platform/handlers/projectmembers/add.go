package projectmembers

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	addprojectmember "naokiagents/service/core/application/usecases/projects/resources/members/add"
)

func (h *Handler) AddMember(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")

	var req AddMemberRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	resp, err := h.addPM.Execute(r.Context(), addprojectmember.Command{
		ProjectID: projectID,
		AccountID: req.AccountID,
		RoleName:  req.RoleName,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, toMemberDTO(resp.Member))
}
