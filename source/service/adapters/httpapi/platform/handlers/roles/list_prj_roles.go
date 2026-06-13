package roles

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	listprojectroles "naokiagents/service/core/application/usecases/projects/resources/roles/list"
)

func (h *Handler) ListProjectRoles(w http.ResponseWriter, r *http.Request) {
	resp, err := h.listPrjRoles.Execute(r.Context(), listprojectroles.Command{})
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, ListProjectRolesResponse{
		Roles: toProjectRoleDTOs(resp.Roles),
	})
}
