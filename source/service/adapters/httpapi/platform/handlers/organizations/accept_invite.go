package organizations

import (
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	acceptinvite "naokiagents/service/core/application/usecases/organizations/members/accept_invite"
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
		code := http.StatusInternalServerError
		msg := "internal server error"
		switch {
		case errors.Is(err, acceptinvite.ErrAuthRequired):
			code, msg = http.StatusUnauthorized, err.Error()
		case errors.Is(err, acceptinvite.ErrNotFound):
			code, msg = http.StatusNotFound, err.Error()
		case errors.Is(err, acceptinvite.ErrAlreadyUsed):
			code, msg = http.StatusConflict, err.Error()
		case errors.Is(err, acceptinvite.ErrAlreadyMember):
			code, msg = http.StatusConflict, err.Error()
		case errors.Is(err, acceptinvite.ErrEmailMismatch):
			code, msg = http.StatusForbidden, err.Error()
		case errors.Is(err, acceptinvite.ErrAccountDisabled):
			code, msg = http.StatusForbidden, err.Error()
		case errors.Is(err, acceptinvite.ErrExpired):
			code, msg = http.StatusGone, err.Error()
		case errors.Is(err, acceptinvite.ErrTokenRequired):
			code, msg = http.StatusBadRequest, err.Error()
		}
		httputil.WriteError(w, code, msg)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]string{
		"organizationId": resp.OrganizationID,
	})
}
