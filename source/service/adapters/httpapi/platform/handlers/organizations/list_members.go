package organizations

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	listorganizationmembers "naokiagents/service/core/application/usecases/organizations/resources/members/list"
)

func (h *Handler) ListMembers(w http.ResponseWriter, r *http.Request) {
	orgID, _ := authctx.OrganizationIDFromContext(r.Context())

	resp, err := h.listMembers.Execute(r.Context(), listorganizationmembers.Command{OrganizationID: orgID})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "list members")
		return
	}

	items := make([]MemberDTO, 0, len(resp.Members))
	for _, m := range resp.Members {
		items = append(items, toMemberDTO(m))
	}
	httputil.WriteJSON(w, http.StatusOK, ListMembersResponse{Members: items})
}
