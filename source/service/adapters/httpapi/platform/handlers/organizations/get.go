package organizations

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	getorganization "naokiagents/service/core/application/usecases/organizations/get"
)

func (h *Handler) GetOrganization(w http.ResponseWriter, r *http.Request) {
	orgID := r.PathValue("orgId")

	resp, err := h.getOrg.Execute(r.Context(), getorganization.Command{OrganizationID: orgID})
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toOrganizationDTO(resp.Organization))
}
