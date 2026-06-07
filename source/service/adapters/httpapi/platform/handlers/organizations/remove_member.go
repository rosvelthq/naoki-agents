package organizations

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	removeorganizationmember "naokiagents/service/core/application/usecases/organizations/resources/members/remove"
)

func (h *Handler) RemoveMember(w http.ResponseWriter, r *http.Request) {
	orgID, _ := authctx.OrganizationIDFromContext(r.Context())
	accountID := r.PathValue("accountId")

	_, err := h.removeMember.Execute(r.Context(), removeorganizationmember.Command{
		OrganizationID: orgID,
		AccountID:      accountID,
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "remove member")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
