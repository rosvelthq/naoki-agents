package output

import (
	"context"

	"naokiagents/service/core/domain/llmspendlimit"
)

// LLMSpendLimitRepository stores an organization's optional monthly LLM caps.
type LLMSpendLimitRepository interface {
	Get(ctx context.Context, organizationID string) (llmspendlimit.Limit, error)
	Put(ctx context.Context, limit llmspendlimit.Limit) error
}
