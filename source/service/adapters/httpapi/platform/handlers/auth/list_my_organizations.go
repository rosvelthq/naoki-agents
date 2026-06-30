package auth

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	listorganizations "naokiagents/service/core/application/usecases/organizations/resources/organizations/list"
)

func (h *Handler) ListMyOrganizations(w http.ResponseWriter, r *http.Request) {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	resp, err := h.listOrganizations.Execute(r.Context(), listorganizations.Command{AccountID: acct.ID})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "list my organizations")
		return
	}

	items := make([]OrganizationMembershipDTO, 0, len(resp.Items))
	for _, o := range resp.Items {
		dto := OrganizationMembershipDTO{
			ID:                  o.ID,
			Name:                o.Name,
			IsAdministrator:     o.CreatorAccountID == acct.ID,
			IsOrganizationOwner: o.IsOrganizationOwner,
		}
		if o.RoleID != nil {
			dto.Role = *o.RoleID
		}
		items = append(items, dto)
	}

	httputil.WriteJSON(w, http.StatusOK, ListMyOrganizationsResponse{Organizations: items})
}
