package organizations

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	createinvite "naokiagents/service/core/application/usecases/organizations/resources/invites/create"
)

func (h *Handler) InviteMember(w http.ResponseWriter, r *http.Request) {
	orgID, _ := authctx.OrganizationIDFromContext(r.Context())

	var req InviteMemberRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	resp, err := h.createInvite.Execute(r.Context(), createinvite.Command{
		OrganizationID: orgID,
		Email:          req.Email,
		RoleName:       req.RoleName,
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "invite member")
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, InviteMemberResponse{
		InviteToken: resp.InviteToken,
		InviteURL:   resp.InviteURL,
	})
}
