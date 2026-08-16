package billing

import "naokiagents/service/core/domain/billing"

type planDTO struct {
	Code            string         `json:"code"`
	Interval        string         `json:"interval"`
	BillingMode     string         `json:"billing_mode"`
	Name            string         `json:"name"`
	Description     string         `json:"description"`
	UnitAmountCents int            `json:"unit_amount_cents"`
	Currency        string         `json:"currency"`
	Limits          map[string]any `json:"limits"`
}

type entitlementEntryDTO struct {
	Limit   any `json:"limit"`
	Current any `json:"current"`
}

type entitlementsDTO struct {
	Package struct {
		Code     string `json:"code"`
		Interval string `json:"interval"`
		Name     string `json:"name"`
	} `json:"package"`
	Status string                         `json:"status"`
	Values map[string]entitlementEntryDTO `json:"values"`
}

type subscriptionDTO struct {
	PlanCode           string  `json:"plan_code"`
	Interval           string  `json:"interval"`
	Status             string  `json:"status"`
	Seats              int64   `json:"seats"`
	CurrentPeriodStart *string `json:"current_period_start"`
	CurrentPeriodEnd   *string `json:"current_period_end"`
	CancelAtPeriodEnd  bool    `json:"cancel_at_period_end"`
}

func limitJSON(l billing.Limit) any {
	if l.Unlimited {
		return nil
	}
	return l.Value
}

func packageLimitsJSON(p billing.Package) map[string]any {
	out := map[string]any{}
	for _, f := range billing.AllFeatures() {
		lim, err := p.Limits.For(f)
		if err != nil {
			continue
		}
		out[string(f)] = limitJSON(lim)
	}
	return out
}

func toPlanDTO(p billing.Package) planDTO {
	return planDTO{
		Code:            p.Code,
		Interval:        string(p.Interval),
		BillingMode:     string(p.BillingMode),
		Name:            p.Name,
		Description:     p.Description,
		UnitAmountCents: p.UnitAmountCents,
		Currency:        p.Currency,
		Limits:          packageLimitsJSON(p),
	}
}
