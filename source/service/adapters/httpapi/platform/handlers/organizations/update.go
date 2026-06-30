package organizations

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	updateorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/update"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) UpdateOrganization(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*updateorganization.UseCase](scope)

	var req UpdateOrganizationRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	resp, err := uc.Execute(r.Context(), updateorganization.Command{
		Name: req.Name,
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "update organization")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toOrganizationDTO(resp.Organization))
}
