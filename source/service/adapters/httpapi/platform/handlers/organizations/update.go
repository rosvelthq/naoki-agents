package organizations

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	updateorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/update"
)

func (h *Handler) UpdateOrganization(w http.ResponseWriter, r *http.Request) {
	orgID, _ := authctx.OrganizationIDFromContext(r.Context())

	var req UpdateOrganizationRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	resp, err := h.updateOrg.Execute(r.Context(), updateorganization.Command{
		OrganizationID: orgID,
		Name:           req.Name,
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "update organization")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toOrganizationDTO(resp.Organization))
}
