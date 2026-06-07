package organizations

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	deleteorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/delete"
)

func (h *Handler) DeleteOrganization(w http.ResponseWriter, r *http.Request) {
	orgID, _ := authctx.OrganizationIDFromContext(r.Context())

	resp, err := h.deleteOrg.Execute(r.Context(), deleteorganization.Command{OrganizationID: orgID})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "delete organization")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, OrganizationWithWarningDTO{Warning: resp.Warning})
}
