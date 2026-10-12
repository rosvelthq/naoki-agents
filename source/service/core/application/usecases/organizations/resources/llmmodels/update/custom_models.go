package update

import (
	"context"
	"naokiagents/service/core/domain/llmcredential"
	"naokiagents/service/core/ports/output"
)

func customModels(ctx context.Context, repo output.LLMOrgCredentialRepository, organizationID string) ([]string, error) {
	if repo == nil {
		return nil, nil
	}
	credential, err := repo.GetByProvider(ctx, organizationID, llmcredential.ProviderOpenAICompatible)
	if err != nil || credential == nil {
		return nil, err
	}
	return append([]string(nil), credential.Models...), nil
}
