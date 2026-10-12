package modelpolicy

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/llmmodelpolicy"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

type Service struct{ repo output.LLMOrgModelRepository }

var _ interfaces.ModelPolicyService = (*Service)(nil)

func NewService(repo output.LLMOrgModelRepository) *Service {
	if repo == nil {
		panic("model policy: org model repository is required")
	}
	return &Service{repo: repo}
}

func (s *Service) Resolve(ctx context.Context, requested string, purpose llmmodelpolicy.Purpose, processDefault string) (string, error) {
	orgID := input.OrganizationIDFromContext(ctx)
	if orgID == "" {
		// No organization scope (internal callers): the platform catalog applies.
		return llmmodelpolicy.Policy{}.Resolve(requested, purpose, processDefault)
	}
	policy, err := s.repo.GetPolicy(ctx, orgID)
	if err != nil {
		return "", err
	}
	return policy.Resolve(requested, purpose, processDefault)
}
