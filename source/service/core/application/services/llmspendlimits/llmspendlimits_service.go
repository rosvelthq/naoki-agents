package llmspendlimits

import (
	"context"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/llmspendlimit"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/ports/output"
)

type Service struct {
	limits output.LLMSpendLimitRepository
	usage  output.LLMUsageRepository
	now    func() time.Time
}

func New(limits output.LLMSpendLimitRepository, usage output.LLMUsageRepository) *Service {
	if limits == nil || usage == nil {
		panic("monthly LLM limits: required dependency is nil")
	}
	return &Service{limits: limits, usage: usage, now: time.Now}
}

func (s *Service) Check(ctx context.Context, organizationID string) error {
	if organizationID == "" {
		return nil
	}
	limit, err := s.limits.Get(ctx, organizationID)
	if err != nil {
		return err
	}
	if limit.MonthlyTokenLimit == nil && limit.MonthlyCreditLimitScaled == nil {
		return nil
	}
	start, end := llmspendlimit.Period(s.now())
	totals, err := s.usage.SumOrganization(ctx, organizationID, llmusage.CurrencyUSD, start, end)
	if err != nil {
		return err
	}
	return llmspendlimit.Check(limit, totals.TotalTokens, totals.CreditsScaled, s.now())
}

var _ interfaces.MonthlyLLMLimitService = (*Service)(nil)
