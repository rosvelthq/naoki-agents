package organizations

import (
	"errors"
	"log"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	dominvite "naokiagents/service/core/domain/invite"
)

func writeInviteTokenError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, dominvite.ErrNotFound):
		httputil.WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, dominvite.ErrAlreadyUsed):
		httputil.WriteError(w, http.StatusConflict, err.Error())
	case errors.Is(err, dominvite.ErrExpired):
		httputil.WriteError(w, http.StatusGone, err.Error())
	case errors.Is(err, dominvite.ErrTokenRequired):
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
	default:
		return false
	}
	return true
}

func writeInviteValidationError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, dominvite.ErrOrganizationIDRequired),
		errors.Is(err, dominvite.ErrInviteIDRequired):
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
	default:
		return false
	}
	return true
}

func writeInviteAccountError(w http.ResponseWriter, err error) bool {
	if errors.Is(err, dominvite.ErrAuthRequired) {
		httputil.WriteError(w, http.StatusUnauthorized, err.Error())
		return true
	}
	return false
}

func writeInviteUseCaseError(w http.ResponseWriter, err error, logPrefix string) {
	if writeInviteTokenError(w, err) || writeInviteValidationError(w, err) || writeInviteAccountError(w, err) {
		return
	}
	log.Printf("%s: %v", logPrefix, err)
	httputil.WriteError(w, http.StatusInternalServerError, "internal server error")
}
