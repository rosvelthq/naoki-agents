package get

import (
	"context"
	"time"

	"naokiagents/service/core/domain/llmspendlimit"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/ports/output"
)

type Command struct{ OrganizationID string }
type Response struct {
	Limit                  llmspendlimit.Limit
	Usage                  llmusage.PeriodTotals
	PeriodStart, PeriodEnd time.Time
}
type UseCase struct {
	limits output.LLMSpendLimitRepository
	usage  output.LLMUsageRepository
	now    func() time.Time
}

func NewUseCase(limits output.LLMSpendLimitRepository, usage output.LLMUsageRepository) *UseCase {
	return &UseCase{limits: limits, usage: usage, now: time.Now}
}
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	limit, err := u.limits.Get(ctx, cmd.OrganizationID)
	if err != nil {
		return Response{}, err
	}
	start, end := llmspendlimit.Period(u.now())
	usage, err := u.usage.SumOrganization(ctx, cmd.OrganizationID, llmusage.CurrencyUSD, start, end)
	if err != nil {
		return Response{}, err
	}
	return Response{Limit: limit, Usage: usage, PeriodStart: start, PeriodEnd: end}, nil
}
