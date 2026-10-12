package verify

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/domain/llmcredential"
	"naokiagents/service/core/ports/output"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if u.keys == nil {
		return Response{}, llmcredential.ErrEncryptionNotConfigured
	}
	if strings.TrimSpace(cmd.ID) == "" {
		return Response{}, llmcredential.ErrInvalid
	}
	orgID := strings.TrimSpace(cmd.OrganizationID)
	credential, err := u.repo.Get(ctx, orgID, cmd.ID)
	if err != nil {
		return Response{}, err
	}
	if credential == nil {
		return Response{}, llmcredential.ErrNotFound
	}
	secret, err := u.keys.Open(ctx, orgID, credential.SealedSecret)
	if err != nil {
		return Response{}, fmt.Errorf("open LLM credential: %w", err)
	}
	defer func() {
		for i := range secret {
			secret[i] = 0
		}
	}()
	client, err := u.factory.BuildOrgClient(credential.Provider, string(secret), credential.BaseURL)
	if err != nil {
		return Response{}, fmt.Errorf("build LLM client: %w", err)
	}
	// Providers authenticate before routing the model, so only a 401/403 says
	// the key is bad; a model or request error still proves it authenticated.
	_, err = client.Complete(ctx, []output.LLMMessage{{Role: output.LLMRoleUser, Content: "Reply OK"}}, output.LLMCompleteOptions{
		Model: verificationModel(*credential), MaxTokens: 1,
	})
	if errors.Is(err, output.ErrLLMTransient) || errors.Is(err, context.DeadlineExceeded) {
		return Response{}, fmt.Errorf("%w: provider unreachable, try again", llmcredential.ErrVerificationUnavailable)
	}
	if errors.Is(err, output.ErrLLMUnauthorized) || errors.Is(err, output.ErrLLMUnreachable) {
		credential.Status = llmcredential.StatusFailing
		credential.VerifiedAt = nil
		credential.LastError = "the provider rejected this API key"
		if errors.Is(err, output.ErrLLMUnreachable) {
			// Nothing answered, so nothing proved the key: a blocked private
			// address or a broken TLS endpoint must not show as active.
			credential.LastError = "could not connect to this endpoint; it must be a public HTTPS address with a valid certificate"
		}
		if updateErr := u.repo.SetVerification(ctx, orgID, credential.ID, credential.Status, nil, credential.LastError); updateErr != nil {
			return Response{}, updateErr
		}
		return Response{Credential: credential.View()}, nil
	}
	if err != nil && ctx.Err() != nil {
		return Response{}, ctx.Err()
	}
	now := time.Now().UTC()
	credential.Status = llmcredential.StatusActive
	credential.VerifiedAt = &now
	credential.LastError = ""
	if err := u.repo.SetVerification(ctx, orgID, credential.ID, credential.Status, &now, ""); err != nil {
		return Response{}, err
	}
	return Response{Credential: credential.View()}, nil
}

func verificationModel(credential llmcredential.Credential) string {
	switch credential.Provider {
	case llmcredential.ProviderOpenAICompatible:
		if len(credential.Models) > 0 {
			return credential.Models[0]
		}
		return ""
	case llmcredential.ProviderOpenAI:
		return "gpt-4o-mini"
	case llmcredential.ProviderAnthropic:
		return "claude-haiku-4-5"
	case llmcredential.ProviderDeepSeek:
		return "deepseek-v4-flash"
	default:
		return "gemini-3.5-flash-lite"
	}
}
