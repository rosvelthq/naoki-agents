package organizations

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	updateorganizationmember "naokiagents/service/core/application/usecases/organizations/resources/members/update"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) UpdateMember(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*updateorganizationmember.UseCase](scope)
	accountID := r.PathValue("accountId")

	var req UpdateMemberRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	resp, err := uc.Execute(r.Context(), updateorganizationmember.Command{
		AccountID:           accountID,
		RoleID:              req.RoleID,
		IsOrganizationOwner: req.IsOrganizationOwner,
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "update member")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toMemberDTO(resp.Member))
}
