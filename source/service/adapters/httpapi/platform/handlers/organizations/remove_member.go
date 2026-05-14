package organizations

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	removeorgmember "naokiagents/service/core/application/usecases/organizations/members/remove"
)

func (h *Handler) RemoveMember(w http.ResponseWriter, r *http.Request) {
	orgID, _ := authctx.OrganizationIDFromContext(r.Context())
	accountID := r.PathValue("accountId")

	_, err := h.removeMember.Execute(r.Context(), removeorgmember.Command{
		OrganizationID: orgID,
		AccountID:      accountID,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
