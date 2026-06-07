package roles

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	listorganizationroles "naokiagents/service/core/application/usecases/organizations/resources/roles/list"
)

func (h *Handler) ListOrgRoles(w http.ResponseWriter, r *http.Request) {
	resp, err := h.listOrgRoles.Execute(r.Context(), listorganizationroles.Command{})
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, ListOrgRolesResponse{
		Roles: toOrgRoleDTOs(resp.Roles),
	})
}
