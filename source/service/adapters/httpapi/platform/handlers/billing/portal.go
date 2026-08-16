package billing

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	startportal "naokiagents/service/core/application/usecases/billing/capabilities/portal/start"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) StartPortal(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*startportal.UseCase](scope)
	resp, err := uc.Execute(r.Context(), startportal.Command{})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "start portal")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]string{"portal_url": resp.PortalURL})
}
