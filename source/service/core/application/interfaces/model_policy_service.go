package interfaces

import (
	"context"

	"naokiagents/service/core/domain/llmmodelpolicy"
)

// ModelPolicyService applies the organization's model catalog copy (L5) to a
// turn: it rejects a disabled model and fills an empty request with the
// organization default for purpose. The organization comes from ctx.
type ModelPolicyService interface {
	Resolve(ctx context.Context, requested string, purpose llmmodelpolicy.Purpose, processDefault string) (string, error)
}
