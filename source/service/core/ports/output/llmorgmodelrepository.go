package output

import (
	"context"
	"time"

	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/llmmodelpolicy"
)

// LLMOrgModelRepository stores an organization's copy of the model catalog.
type LLMOrgModelRepository interface {
	GetPolicy(ctx context.Context, organizationID string) (llmmodelpolicy.Policy, error)
	// ReplacePolicy swaps the whole copy atomically; an empty policy resets the
	// organization to the platform catalog.
	ReplacePolicy(ctx context.Context, organizationID string, policy llmmodelpolicy.Policy) error
}

// LLMModelCatalog lists the platform catalog (apv_llm_models) active at a time.
type LLMModelCatalog interface {
	ActiveModels(at time.Time) []appvars.LLMModel
}
