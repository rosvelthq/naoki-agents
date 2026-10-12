package update

import (
	"context"

	"naokiagents/service/core/domain/llmspendlimit"
	"naokiagents/service/core/ports/output"
)

type Command struct {
	OrganizationID, UpdatedBy                   string
	MonthlyTokenLimit, MonthlyCreditLimitScaled *int64
}
type Response struct{ Limit llmspendlimit.Limit }
type UseCase struct {
	repo output.LLMSpendLimitRepository
}

func NewUseCase(repo output.LLMSpendLimitRepository) *UseCase {
	if repo == nil {
		panic("update LLM spend limit: repository is required")
	}
	return &UseCase{repo: repo}
}
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	limit := llmspendlimit.Limit{OrganizationID: cmd.OrganizationID, UpdatedBy: cmd.UpdatedBy, MonthlyTokenLimit: cmd.MonthlyTokenLimit, MonthlyCreditLimitScaled: cmd.MonthlyCreditLimitScaled}
	if err := limit.Validate(); err != nil {
		return Response{}, err
	}
	if err := u.repo.Put(ctx, limit); err != nil {
		return Response{}, err
	}
	return Response{Limit: limit}, nil
}
