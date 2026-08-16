package billing

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	"naokiagents/service/core/application/interfaces"
	getentitlement "naokiagents/service/core/application/usecases/billing/resources/entitlements/get"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) GetEntitlements(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*getentitlement.UseCase](scope)
	resp, err := uc.Execute(r.Context(), getentitlement.Command{})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "get billing entitlements")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toEntitlementsDTO(resp.Snapshot))
}

func toEntitlementsDTO(snap interfaces.EntitlementsSnapshot) entitlementsDTO {
	dto := entitlementsDTO{
		Status: string(snap.Subscription.Status),
		Values: map[string]entitlementEntryDTO{},
	}
	dto.Package.Code = snap.Package.Code
	dto.Package.Interval = string(snap.Package.Interval)
	dto.Package.Name = snap.Package.Name
	for _, f := range billing.AllFeatures() {
		ev := snap.Values[f]
		entry := entitlementEntryDTO{Limit: limitJSON(ev.Limit)}
		if f == billing.FeatureThreadsPerTicket || ev.Current == nil {
			entry.Current = nil
		} else {
			entry.Current = *ev.Current
		}
		dto.Values[string(f)] = entry
	}
	return dto
}
