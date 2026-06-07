package authhttperr

import (
	"errors"
	"log"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	authsession "naokiagents/service/core/application/errors/authsession"
	"naokiagents/service/core/ports/output"
)

func WriteSigninError(w http.ResponseWriter, err error, logPrefix string) {
	if errors.Is(err, authsession.ErrInvalidCredentials) {
		httputil.WriteError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	writeSessionError(w, err, logPrefix)
}

func WriteSignupError(w http.ResponseWriter, err error, logPrefix string) {
	if errors.Is(err, authsession.ErrInvalidCredentials) {
		httputil.WriteError(w, http.StatusBadRequest, "signup failed")
		return
	}
	writeSessionError(w, err, logPrefix)
}

func WriteVerifyOTPError(w http.ResponseWriter, err error, logPrefix string) {
	switch {
	case errors.Is(err, output.ErrOTPInvalid):
		httputil.WriteError(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, output.ErrOTPRateLimited):
		httputil.WriteError(w, http.StatusTooManyRequests, err.Error())
	default:
		writeSessionError(w, err, logPrefix)
	}
}

func writeSessionError(w http.ResponseWriter, err error, logPrefix string) {
	log.Printf("%s: %v", logPrefix, err)
	httputil.WriteError(w, http.StatusInternalServerError, "internal server error")
}

func WriteSendOTPError(w http.ResponseWriter, err error, logPrefix string) {
	switch {
	case errors.Is(err, output.ErrOTPRateLimited):
		httputil.WriteError(w, http.StatusTooManyRequests, err.Error())
	default:
		writeSessionError(w, err, logPrefix)
	}
}
