package auth

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	loginaccount "naokiagents/service/core/application/usecases/accounts/login"
)

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	if req.Email == "" || req.Password == "" {
		httputil.WriteError(w, http.StatusBadRequest, "email and password are required")
		return
	}

	resp, err := h.login.Execute(r.Context(), loginaccount.Command{
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusUnauthorized, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toLoginResponse(&resp))
}
