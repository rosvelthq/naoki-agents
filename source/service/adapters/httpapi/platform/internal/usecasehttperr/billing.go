package usecasehttperr

import (
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/core/domain/billing"
)

// BillingLimitResponse is the stable HTTP 402 body for plan quota exhaustion.
type BillingLimitResponse struct {
	Error   string          `json:"error"`
	Code    string          `json:"code"`
	Feature billing.Feature `json:"feature"`
	Limit   int64           `json:"limit"`
	Current int64           `json:"current"`
}

func WriteBillingLimitError(w http.ResponseWriter, err error) bool {
	var reached *billing.ErrLimitReached
	if !errors.As(err, &reached) || reached == nil {
		return false
	}
	httputil.WriteJSON(w, http.StatusPaymentRequired, BillingLimitResponse{
		Error:   "plan limit reached",
		Code:    "plan_limit_reached",
		Feature: reached.Feature,
		Limit:   reached.Limit,
		Current: reached.Current,
	})
	return true
}
