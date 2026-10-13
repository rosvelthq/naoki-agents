package modelpolicy

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/llmcredential"
	"naokiagents/service/core/domain/llmmodelpolicy"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

type Service struct {
	repo        output.LLMOrgModelRepository
	credentials output.LLMOrgCredentialRepository
}

var _ interfaces.ModelPolicyService = (*Service)(nil)

// NewService builds the policy service. credentials may be nil (no own keys):
// custom models are then never allowed.
func NewService(repo output.LLMOrgModelRepository, credentials output.LLMOrgCredentialRepository) *Service {
	if repo == nil {
		panic("model policy: org model repository is required")
	}
	return &Service{repo: repo, credentials: credentials}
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
	if s.credentials != nil {
		credential, err := s.credentials.GetByProvider(ctx, orgID, llmcredential.ProviderOpenAICompatible)
		if err != nil {
			return "", err
		}
		if credential != nil {
			policy.Declared = credential.Models
		}
	}
	return policy.Resolve(requested, purpose, processDefault)
}
