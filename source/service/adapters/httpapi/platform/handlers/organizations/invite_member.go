package organizations

import (
	"errors"
	"log"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	inviteorgmember "naokiagents/service/core/application/usecases/organizations/members/invite"
)

func (h *Handler) InviteMember(w http.ResponseWriter, r *http.Request) {
	orgID, _ := authctx.OrganizationIDFromContext(r.Context())

	var req InviteMemberRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	resp, err := h.inviteMember.Execute(r.Context(), inviteorgmember.Command{
		OrganizationID: orgID,
		Email:          req.Email,
		RoleName:       req.RoleName,
	})
	if err != nil {
		var valErr *inviteorgmember.ValidationError
		if errors.As(err, &valErr) {
			httputil.WriteError(w, http.StatusBadRequest, valErr.Message)
		} else {
			log.Printf("invite member: %v", err)
			httputil.WriteError(w, http.StatusInternalServerError, "internal server error")
		}
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, InviteMemberResponse{
		InviteToken: resp.InviteToken,
		InviteURL:   resp.InviteURL,
	})
}
