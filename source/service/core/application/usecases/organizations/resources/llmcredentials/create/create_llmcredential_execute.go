package create

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/llmcredential"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if u.keys == nil {
		return Response{}, llmcredential.ErrEncryptionNotConfigured
	}
	orgID := strings.TrimSpace(cmd.OrganizationID)
	apiKey := strings.TrimSpace(cmd.APIKey)
	if orgID == "" || !cmd.Provider.IsValid() || strings.TrimSpace(cmd.Label) == "" || apiKey == "" {
		return Response{}, fmt.Errorf("%w: provider, label, api_key, and organization are required", llmcredential.ErrInvalid)
	}
	// A custom endpoint would let an org point our servers at any host (SSRF);
	// it arrives with custom providers, behind an allowlist.
	if strings.TrimSpace(cmd.BaseURL) != "" {
		return Response{}, fmt.Errorf("%w: base_url is not supported yet", llmcredential.ErrInvalid)
	}
	existing, err := u.repo.GetByProvider(ctx, orgID, cmd.Provider)
	if err != nil {
		return Response{}, err
	}
	if existing == nil {
		if err := u.entitlements.Check(ctx, interfaces.EntitlementCheck{OrganizationID: orgID, Feature: billing.FeatureCustomLLMKeys, Requested: 1}); err != nil {
			return Response{}, err
		}
	}
	plaintext := []byte(apiKey)
	defer func() {
		for i := range plaintext {
			plaintext[i] = 0
		}
	}()
	sealed, err := u.keys.Seal(ctx, orgID, plaintext)
	if err != nil {
		return Response{}, fmt.Errorf("seal LLM credential: %w", err)
	}
	credential, err := llmcredential.New(cmd.Provider, cmd.Label, sealed, llmcredential.Last4(apiKey), cmd.BaseURL, cmd.AccountID)
	if err != nil {
		return Response{}, err
	}
	credential.OrganizationID = orgID
	stored, err := u.repo.Upsert(ctx, credential)
	if err != nil {
		return Response{}, err
	}
	return Response{Credential: stored.View()}, nil
}
