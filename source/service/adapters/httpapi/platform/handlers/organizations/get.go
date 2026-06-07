package organizations

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	getorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/get"
)

func (h *Handler) GetOrganization(w http.ResponseWriter, r *http.Request) {
	orgID, _ := authctx.OrganizationIDFromContext(r.Context())

	resp, err := h.getOrg.Execute(r.Context(), getorganization.Command{OrganizationID: orgID})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "get organization")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toOrganizationDTO(resp.Organization))
}
