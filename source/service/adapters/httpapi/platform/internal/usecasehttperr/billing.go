package usecasehttperr

import (
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/llmspendlimit"
)

// BillingLimitResponse is the stable HTTP 402 body for plan quota exhaustion.
type BillingLimitResponse struct {
	Error   string          `json:"error"`
	Code    string          `json:"code"`
	Feature billing.Feature `json:"feature"`
	Limit   int64           `json:"limit"`
	Current int64           `json:"current"`
}

// MonthlyLLMLimitResponse is the stable 402 envelope for organization caps.
type MonthlyLLMLimitResponse struct {
	Error     string `json:"error"`
	Code      string `json:"code"`
	Dimension string `json:"dimension"`
	Limit     int64  `json:"limit"`
	Current   int64  `json:"current"`
}

func WriteMonthlyLLMLimitError(w http.ResponseWriter, err error) bool {
	var reached *llmspendlimit.ErrMonthlyLimitReached
	if !errors.As(err, &reached) || reached == nil {
		return false
	}
	httputil.WriteJSON(w, http.StatusPaymentRequired, MonthlyLLMLimitResponse{Error: "monthly LLM limit reached", Code: "llm_monthly_limit_reached", Dimension: reached.Dimension, Limit: reached.Limit, Current: reached.Current})
	return true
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
