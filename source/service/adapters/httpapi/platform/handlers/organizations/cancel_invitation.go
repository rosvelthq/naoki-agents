package organizations

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	cancelinvite "naokiagents/service/core/application/usecases/organizations/resources/invites/cancel"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) CancelInvitation(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*cancelinvite.UseCase](scope)
	inviteID := r.PathValue("inviteId")

	_, err = uc.Execute(r.Context(), cancelinvite.Command{
		InviteID: inviteID,
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "cancel invitation")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
