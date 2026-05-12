package roles

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	listorgroles "naokiagents/service/core/application/usecases/organizations/roles/list"
)

func (h *Handler) ListOrgRoles(w http.ResponseWriter, r *http.Request) {
	resp, err := h.listOrgRoles.Execute(r.Context(), listorgroles.Command{})
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, ListOrgRolesResponse{
		Roles: toOrgRoleDTOs(resp.Roles),
	})
}
