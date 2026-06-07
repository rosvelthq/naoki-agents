package organizations

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	updateorganizationmember "naokiagents/service/core/application/usecases/organizations/resources/members/update"
)

func (h *Handler) UpdateMember(w http.ResponseWriter, r *http.Request) {
	orgID, _ := authctx.OrganizationIDFromContext(r.Context())
	accountID := r.PathValue("accountId")

	var req UpdateMemberRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	resp, err := h.updateMember.Execute(r.Context(), updateorganizationmember.Command{
		OrganizationID:      orgID,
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
