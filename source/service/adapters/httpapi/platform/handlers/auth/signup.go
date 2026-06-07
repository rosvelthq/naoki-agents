package auth

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authhttperr"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	signup "naokiagents/service/core/application/usecases/identity/capabilities/authentication/signup"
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

	resp, err := h.signup.Execute(r.Context(), signup.Command{
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		authhttperr.WriteSignupError(w, err, "signup")
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, toSignupResponse(&resp))
}
