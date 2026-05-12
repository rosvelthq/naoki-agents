package auth

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	listorganizations "naokiagents/service/core/application/usecases/organizations/list"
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

	items := make([]OrganizationMembershipDTO, 0, len(resp.Items))
	for _, o := range resp.Items {
		dto := OrganizationMembershipDTO{
			ID:              o.ID,
			Name:            o.Name,
			IsAdministrator: o.CreatorAccountID == acct.ID,
		}
		// Enrich with member info (role and owner status)
		if member, err := h.orgs.GetMember(r.Context(), o.ID, acct.ID); err == nil && member != nil {
			dto.IsOrganizationOwner = member.IsOrganizationOwner
			if member.RoleID != nil {
				dto.Role = *member.RoleID
			}
		}
		items = append(items, dto)
	}
	httputil.WriteJSON(w, http.StatusOK, ListMyOrganizationsResponse{Organizations: items})
}
