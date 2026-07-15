package organizations

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	createinvite "naokiagents/service/core/application/usecases/organizations/resources/invites/create"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) InviteMember(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*createinvite.UseCase](scope)

	var req InviteMemberRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	resp, err := uc.Execute(r.Context(), createinvite.Command{
		Email:    req.Email,
		RoleName: req.RoleName,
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
