package output

import (
	"context"
	"time"

	"naokiagents/service/core/domain/llmcredential"
)

type LLMOrgCredentialRepository interface {
	List(ctx context.Context, organizationID string) ([]llmcredential.Credential, error)
	Get(ctx context.Context, organizationID, id string) (*llmcredential.Credential, error)
	GetByProvider(ctx context.Context, organizationID string, provider llmcredential.Provider) (*llmcredential.Credential, error)
	Upsert(ctx context.Context, credential llmcredential.Credential) (llmcredential.Credential, error)
	Delete(ctx context.Context, organizationID, id string) error
	SetVerification(ctx context.Context, organizationID, id string, status llmcredential.Status, verifiedAt *time.Time, lastError string) error
	CountByOrganization(ctx context.Context, organizationID string) (int64, error)
}

type OrgLLMClientFactory interface {
	BuildOrgClient(provider llmcredential.Provider, apiKey, baseURL string) (LLMClient, error)
}

type OrgLLMCredentialRouter interface {
	UsesOrgCredential(ctx context.Context, model string) (bool, error)
}
