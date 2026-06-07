package organizations

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	cancelinvite "naokiagents/service/core/application/usecases/organizations/resources/invites/cancel"
)

func (h *Handler) CancelInvitation(w http.ResponseWriter, r *http.Request) {
	orgID, _ := authctx.OrganizationIDFromContext(r.Context())
	inviteID := r.PathValue("inviteId")

	_, err := h.cancelInvite.Execute(r.Context(), cancelinvite.Command{
		OrganizationID: orgID,
		InviteID:       inviteID,
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "cancel invitation")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
