package organizations

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	acceptinvite "naokiagents/service/core/application/usecases/organizations/members/accept_invite"
)

func (h *Handler) AcceptInvite(w http.ResponseWriter, r *http.Request) {
	acct, _ := authctx.AccountFromContext(r.Context())
	token := r.PathValue("token")

	resp, err := h.acceptInvite.Execute(r.Context(), acceptinvite.Command{
		Token:     token,
		AccountID: acct.ID,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]string{
		"organizationId": resp.OrganizationID,
	})
}
