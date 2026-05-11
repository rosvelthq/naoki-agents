package auth

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	registeraccount "naokiagents/service/core/application/usecases/identity/register"
)

func (h *Handler) Signup(w http.ResponseWriter, r *http.Request) {
	var req SignupRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	if req.Email == "" || req.Password == "" {
		httputil.WriteError(w, http.StatusBadRequest, "email and password are required")
		return
	}

	resp, err := h.register.Execute(r.Context(), registeraccount.Command{
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, toRegisterResponse(&resp))
}
