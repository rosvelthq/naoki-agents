// Package library contains catalog assembly shared by the LLM model endpoints.
package library

import (
	"context"
	"strings"

	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/llmcredential"
	"naokiagents/service/core/domain/llmmodelpolicy"
	"naokiagents/service/core/ports/output"
)

// BuildCatalog merges the saved policy with the platform catalog and annotates
// each model with whether the workspace can currently route it.
func BuildCatalog(
	ctx context.Context,
	organizationID string,
	policy llmmodelpolicy.Policy,
	platform []appvars.LLMModel,
	credentials output.LLMOrgCredentialRepository,
	providers output.LLMProviderAvailability,
) (llmmodelpolicy.Catalog, error) {
	var rows []llmcredential.Credential
	if credentials != nil {
		var err error
		rows, err = credentials.List(ctx, organizationID)
		if err != nil {
			return llmmodelpolicy.Catalog{}, err
		}
	}
	byProvider := make(map[llmcredential.Provider]llmcredential.Credential, len(rows))
	for _, credential := range rows {
		byProvider[credential.Provider] = credential
	}
	custom := append([]string(nil), byProvider[llmcredential.ProviderOpenAICompatible].Models...)
	catalog := llmmodelpolicy.BuildCatalog(policy, platform, custom)
	for i := range catalog.Models {
		model := &catalog.Models[i]
		if model.Provider == "custom" {
			credential, ok := byProvider[llmcredential.ProviderOpenAICompatible]
			model.Available = ok && credential.Status != llmcredential.StatusFailing
			continue
		}
		if providers != nil && providers.ProviderConfigured(model.Provider) {
			model.Available = true
			continue
		}
		provider := llmcredential.Provider(strings.ToLower(strings.TrimSpace(model.Provider)))
		credential, ok := byProvider[provider]
		model.Available = ok && credential.Status != llmcredential.StatusFailing
	}
	return catalog, nil
}
