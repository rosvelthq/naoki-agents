package organizations

import (
	"net/http"
	"time"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	previewinvite "naokiagents/service/core/application/usecases/organizations/resources/invites/preview"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) PreviewInvitation(w http.ResponseWriter, r *http.Request) {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
		return
	}

	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*previewinvite.UseCase](scope)

	resp, err := uc.Execute(r.Context(), previewinvite.Command{
		Token:        r.PathValue("token"),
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
