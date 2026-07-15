package projectmembers

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	listprojectmembers "naokiagents/service/core/application/usecases/projects/resources/members/list"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) ListMembers(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*listprojectmembers.UseCase](scope)
	projectID := r.PathValue("projectId")

	resp, err := uc.Execute(r.Context(), listprojectmembers.Command{ProjectID: projectID})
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
