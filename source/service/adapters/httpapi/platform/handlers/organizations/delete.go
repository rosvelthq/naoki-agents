package organizations

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	deleteorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/delete"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) DeleteOrganization(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*deleteorganization.UseCase](scope)

	resp, err := uc.Execute(r.Context(), deleteorganization.Command{})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "delete organization")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, OrganizationWithWarningDTO{Warning: resp.Warning})
}
