package llmspendlimits

import (
	"errors"
	"io"
	"net/http"
	"time"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	getlimit "naokiagents/service/core/application/usecases/organizations/resources/llmspendlimits/get"
	updatelimit "naokiagents/service/core/application/usecases/organizations/resources/llmspendlimits/update"
	"naokiagents/service/core/domain/llmspendlimit"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/ports/input"
)

type Handler struct {
	get    *getlimit.UseCase
	update *updatelimit.UseCase
}

func NewHandler(get *getlimit.UseCase, update *updatelimit.UseCase) *Handler {
	return &Handler{get: get, update: update}
}

type request struct {
	MonthlyTokenLimit  *int64   `json:"monthly_token_limit"`
	MonthlyCreditLimit *float64 `json:"monthly_credit_limit"`
}
type usageDTO struct {
	Tokens      int64     `json:"tokens"`
	Credits     float64   `json:"credits"`
	PeriodStart time.Time `json:"period_start"`
	PeriodEnd   time.Time `json:"period_end"`
}
type response struct {
	MonthlyTokenLimit  *int64   `json:"monthly_token_limit"`
	MonthlyCreditLimit *float64 `json:"monthly_credit_limit"`
	Usage              usageDTO `json:"usage"`
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	resp, err := h.get.Execute(r.Context(), getlimit.Command{OrganizationID: input.OrganizationIDFromContext(r.Context())})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "get LLM spend limits")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toDTO(resp.Limit.MonthlyTokenLimit, resp.Limit.MonthlyCreditLimitScaled, resp.Usage.TotalTokens, resp.Usage.CreditsScaled, resp.Usage.CreditsScaleFactor, resp.PeriodStart, resp.PeriodEnd))
}
func (h *Handler) Put(w http.ResponseWriter, r *http.Request) {
	var body request
	if err := httputil.DecodeBody(r, &body); err != nil && !errors.Is(err, io.EOF) {
		// The decoder's text names Go types; say what a valid body looks like.
		httputil.WriteError(w, http.StatusBadRequest, "monthly_token_limit must be a whole number and monthly_credit_limit a number, both from zero up, or null for no limit")
		return
	}
	var scaled *int64
	if body.MonthlyCreditLimit != nil {
		if *body.MonthlyCreditLimit < 0 {
			httputil.WriteError(w, http.StatusBadRequest, "monthly_credit_limit must be non-negative")
			return
		}
		// Above this the scaled value no longer fits in 64 bits.
		if *body.MonthlyCreditLimit > llmspendlimit.MaxMonthlyCredits {
			httputil.WriteError(w, http.StatusBadRequest, "monthly_credit_limit must be at most 1000000000000")
			return
		}
		value := llmusage.MajorToScaled(*body.MonthlyCreditLimit)
		scaled = &value
	}
	account, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
		return
	}
	_, err := h.update.Execute(r.Context(), updatelimit.Command{OrganizationID: input.OrganizationIDFromContext(r.Context()), UpdatedBy: account.ID, MonthlyTokenLimit: body.MonthlyTokenLimit, MonthlyCreditLimitScaled: scaled})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "update LLM spend limits")
		return
	}
	current, err := h.get.Execute(r.Context(), getlimit.Command{OrganizationID: input.OrganizationIDFromContext(r.Context())})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "get updated LLM spend limits")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toDTO(current.Limit.MonthlyTokenLimit, current.Limit.MonthlyCreditLimitScaled, current.Usage.TotalTokens, current.Usage.CreditsScaled, current.Usage.CreditsScaleFactor, current.PeriodStart, current.PeriodEnd))
}
func toDTO(tokens, credits *int64, usedTokens, usedCredits, factor int64, start, end time.Time) response {
	var creditMajor *float64
	if credits != nil {
		v := llmusage.CreditsToMajor(*credits, llmusage.DefaultCreditsScaleFactor)
		creditMajor = &v
	}
	return response{MonthlyTokenLimit: tokens, MonthlyCreditLimit: creditMajor, Usage: usageDTO{Tokens: usedTokens, Credits: llmusage.CreditsToMajor(usedCredits, factor), PeriodStart: start, PeriodEnd: end}}
}
