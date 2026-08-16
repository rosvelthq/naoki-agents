package billing

import (
	"net/http"
	"time"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	getsubscription "naokiagents/service/core/application/usecases/billing/resources/subscriptions/get"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) GetSubscription(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*getsubscription.UseCase](scope)
	resp, err := uc.Execute(r.Context(), getsubscription.Command{})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "get billing subscription")
		return
	}
	sub := resp.Subscription
	dto := subscriptionDTO{
		PlanCode:          sub.Package.Code,
		Interval:          string(sub.Package.Interval),
		Status:            string(sub.Status),
		Seats:             sub.Seats,
		CancelAtPeriodEnd: sub.CancelAtPeriodEnd,
	}
	dto.CurrentPeriodStart = rfc3339(sub.CurrentPeriodStart)
	dto.CurrentPeriodEnd = rfc3339(sub.CurrentPeriodEnd)
	httputil.WriteJSON(w, http.StatusOK, dto)
}

func rfc3339(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}
