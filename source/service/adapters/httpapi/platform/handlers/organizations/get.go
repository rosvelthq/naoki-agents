package organizations

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	getorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/get"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) GetOrganization(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*getorganization.UseCase](scope)
	resp, err := uc.Execute(r.Context(), getorganization.Command{})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "get organization")
		return
	}

	dto := toOrganizationDTO(resp.Organization)
	dto.LogoSignedURL = resp.LogoSignedURL
	httputil.WriteJSON(w, http.StatusOK, dto)
}
