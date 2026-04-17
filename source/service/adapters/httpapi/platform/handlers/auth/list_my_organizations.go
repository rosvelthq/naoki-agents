package auth

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	listorganizations "naokiagents/service/core/application/usecases/accounts/listorganizations"
)

func (h *Handler) ListMyOrganizations(w http.ResponseWriter, r *http.Request) {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	resp, err := h.listOrganizations.Execute(r.Context(), listorganizations.Command{AccountID: acct.ID})
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	items := make([]OrganizationMembershipDTO, len(resp.Items))
	for i, o := range resp.Items {
		items[i] = OrganizationMembershipDTO{
			ID:              o.ID,
			Name:            o.Name,
			IsAdministrator: o.AdministratorAccount == acct.ID,
		}
	}
	httputil.WriteJSON(w, http.StatusOK, ListMyOrganizationsResponse{Organizations: items})
}
