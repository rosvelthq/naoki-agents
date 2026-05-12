package organizations

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	inviteorgmember "naokiagents/service/core/application/usecases/organizations/members/invite"
)

func (h *Handler) InviteMember(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgId")

	var req InviteMemberRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	resp, err := h.inviteMember.Execute(r.Context(), inviteorgmember.Command{
		OrganizationID: orgID,
		Email:          req.Email,
		RoleID:         req.RoleID,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, InviteMemberResponse{
		InviteToken: resp.InviteToken,
		InviteURL:   resp.InviteURL,
	})
}
