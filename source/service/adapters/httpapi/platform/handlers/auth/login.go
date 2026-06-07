package auth

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authhttperr"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	signin "naokiagents/service/core/application/usecases/identity/capabilities/authentication/signin"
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

	resp, err := h.signin.Execute(r.Context(), signin.Command{
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		authhttperr.WriteSigninError(w, err, "login")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toSigninResponse(&resp))
}
