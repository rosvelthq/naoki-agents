package organizations

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	createorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/create"
)

func (h *Handler) CreateOrganization(w http.ResponseWriter, r *http.Request) {
	acct, _ := authctx.AccountFromContext(r.Context())

	var req CreateOrganizationRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	resp, err := h.createOrg.Execute(r.Context(), createorganization.Command{
		AccountID: acct.ID,
		Name:      req.Name,
		Namespace: req.Namespace,
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "create organization")
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, toOrganizationDTO(resp.Organization))
}
