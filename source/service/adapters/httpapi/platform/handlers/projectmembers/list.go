package projectmembers

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	listprojectmembers "naokiagents/service/core/application/usecases/projects/resources/members/list"
)

func (h *Handler) ListMembers(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")

	resp, err := h.listPM.Execute(r.Context(), listprojectmembers.Command{ProjectID: projectID})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	items := make([]MemberDTO, 0, len(resp.Members))
	for _, m := range resp.Members {
		items = append(items, toMemberDTO(m))
	}
	httputil.WriteJSON(w, http.StatusOK, ListMembersResponse{Members: items})
}
