package auth

import (
	"net/http"
	"strings"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
)

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	_, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")

	if err := h.auth.Logout(r.Context(), token); err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
