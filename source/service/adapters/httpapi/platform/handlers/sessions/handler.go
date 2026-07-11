package sessions

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
)

type Handler struct{}

func NewHandler() *Handler { return &Handler{} }

func (h *Handler) accountID(r *http.Request) (string, bool) {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok || acct == nil || acct.ID == "" {
		return "", false
	}
	return acct.ID, true
}
