package organizations

import (
	"errors"
	"log"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	acceptinvite "naokiagents/service/core/application/usecases/organizations/members/acceptinvite"
	"naokiagents/service/core/domain/organization"
)

func (h *Handler) AcceptInvite(w http.ResponseWriter, r *http.Request) {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
		return
	}
	token := r.PathValue("token")

	resp, err := h.acceptInvite.Execute(r.Context(), acceptinvite.Command{
		Token:        token,
		AccountID:    acct.ID,
		AccountEmail: acct.Email,
	})
	if err != nil {
		if writeInviteTokenError(w, err) || writeInviteAccountError(w, err) {
			return
		}
		switch {
		case errors.Is(err, organization.ErrAlreadyMember):
			httputil.WriteError(w, http.StatusConflict, err.Error())
		case errors.Is(err, organization.ErrAccountDisabled):
			httputil.WriteError(w, http.StatusForbidden, err.Error())
		default:
			log.Printf("accept invitation: %v", err)
			httputil.WriteError(w, http.StatusInternalServerError, "internal server error")
		}
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]string{
		"organizationId": resp.OrganizationID,
	})
}
