package auth

import (
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	sendotp "naokiagents/service/core/application/usecases/identity/sendotp"
	verifyotp "naokiagents/service/core/application/usecases/identity/verifyotp"
	"naokiagents/service/core/ports/output"
)

func (h *Handler) SendOTP(w http.ResponseWriter, r *http.Request) {
	var req SendOTPRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	if req.Email == "" {
		httputil.WriteError(w, http.StatusBadRequest, "email is required")
		return
	}

	if _, err := h.sendOTP.Execute(r.Context(), sendotp.Command{Email: req.Email}); err != nil {
		switch {
		case errors.Is(err, output.ErrOTPRateLimited):
			httputil.WriteError(w, http.StatusTooManyRequests, err.Error())
		default:
			httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) VerifyOTP(w http.ResponseWriter, r *http.Request) {
	var req VerifyOTPRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	if req.Email == "" || req.Code == "" {
		httputil.WriteError(w, http.StatusBadRequest, "email and code are required")
		return
	}

	resp, err := h.verifyOTP.Execute(r.Context(), verifyotp.Command{Email: req.Email, Code: req.Code})
	if err != nil {
		switch {
		case errors.Is(err, output.ErrOTPInvalid):
			httputil.WriteError(w, http.StatusUnauthorized, err.Error())
		case errors.Is(err, output.ErrOTPRateLimited):
			httputil.WriteError(w, http.StatusTooManyRequests, err.Error())
		default:
			httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toVerifyOTPResponse(&resp))
}
