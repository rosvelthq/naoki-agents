package organizations

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	listorganizationmembers "naokiagents/service/core/application/usecases/organizations/resources/members/list"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) ListMembers(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*listorganizationmembers.UseCase](scope)

	resp, err := uc.Execute(r.Context(), listorganizationmembers.Command{})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "list members")
		return
	}

	items := make([]MemberDTO, 0, len(resp.Members))
	for _, m := range resp.Members {
		dto := toMemberDTO(m)
		dto.AvatarSignedURL = resp.AvatarSignedURLs[m.ID]
		items = append(items, dto)
	}

	httputil.WriteJSON(w, http.StatusOK, ListMembersResponse{Members: items})
}
