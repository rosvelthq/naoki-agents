package billing

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	startcheckout "naokiagents/service/core/application/usecases/billing/capabilities/checkout/start"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/infrastructure/di"
)

type checkoutRequest struct {
	PlanCode string `json:"plan_code"`
	Interval string `json:"interval"`
}

func (h *Handler) StartCheckout(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	var req checkoutRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	uc := di.MustGet[*startcheckout.UseCase](scope)
	resp, err := uc.Execute(r.Context(), startcheckout.Command{
		PlanCode: req.PlanCode,
		Interval: billing.Interval(req.Interval),
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "start checkout")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]string{"checkout_url": resp.CheckoutURL})
}
