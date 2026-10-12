package chat

import (
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	domchat "naokiagents/service/core/domain/chat"
)

func writeChatError(w http.ResponseWriter, err error) {
	if usecasehttperr.WriteModelPolicyError(w, err) || usecasehttperr.WriteBillingLimitError(w, err) || usecasehttperr.WriteMonthlyLLMLimitError(w, err) {
		return
	}
	switch {
	case errors.Is(err, domchat.ErrInvalid):
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domchat.ErrNotFound):
		httputil.WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, domchat.ErrBusy):
		httputil.WriteError(w, http.StatusConflict, err.Error())
	case errors.Is(err, domchat.ErrProviderUnavailable):
		httputil.WriteError(w, http.StatusServiceUnavailable, err.Error())
	default:
		httputil.WriteError(w, http.StatusInternalServerError, "internal server error")
	}
}

func accountIDOrError(w http.ResponseWriter, h *Handler, r *http.Request) (string, bool) {
	accountID, ok := h.accountID(r)
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "auth required")
		return "", false
	}
	return accountID, true
}
