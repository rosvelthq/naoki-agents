package organizations

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	acceptinvite "naokiagents/service/core/application/usecases/organizations/capabilities/invites/accept"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) AcceptInvite(w http.ResponseWriter, r *http.Request) {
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

	uc := di.MustGet[*acceptinvite.UseCase](scope)

	resp, err := uc.Execute(r.Context(), acceptinvite.Command{
		Token:        r.PathValue("token"),
		AccountID:    acct.ID,
		AccountEmail: acct.Email,
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "accept invitation")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]string{
		"organizationId": resp.OrganizationID,
	})
}
