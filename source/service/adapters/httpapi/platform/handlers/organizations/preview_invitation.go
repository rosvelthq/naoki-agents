package organizations

import (
	"net/http"
	"time"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	previewinvite "naokiagents/service/core/application/usecases/organizations/resources/invites/preview"
)

func (h *Handler) PreviewInvitation(w http.ResponseWriter, r *http.Request) {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
		return
	}
	token := r.PathValue("token")

	resp, err := h.previewInvite.Execute(r.Context(), previewinvite.Command{
		Token:        token,
		AccountID:    acct.ID,
		AccountEmail: acct.Email,
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "preview invitation")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, InvitePreviewResponse{
		OrganizationName: resp.OrganizationName,
		Email:            resp.Email,
		ExpiresAt:        resp.ExpiresAt.UTC().Format(time.RFC3339),
	})
}
