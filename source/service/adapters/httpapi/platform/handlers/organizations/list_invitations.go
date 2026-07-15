package organizations

import (
	"net/http"
	"time"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	listinvites "naokiagents/service/core/application/usecases/organizations/resources/invites/list"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) ListInvitations(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*listinvites.UseCase](scope)

	resp, err := uc.Execute(r.Context(), listinvites.Command{})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "list invitations")
		return
	}

	items := make([]InvitationDTO, 0, len(resp.Invitations))
	for _, inv := range resp.Invitations {
		dto := InvitationDTO{
			ID:        inv.ID,
			Email:     inv.Email,
			InvitedAt: inv.CreatedAt.UTC().Format(time.RFC3339),
			ExpiresAt: inv.ExpiresAt.UTC().Format(time.RFC3339),
		}
		if inv.RoleID != "" {
			dto.RoleID = inv.RoleID
		}
		items = append(items, dto)
	}

	httputil.WriteJSON(w, http.StatusOK, ListInvitationsResponse{Invitations: items})
}
