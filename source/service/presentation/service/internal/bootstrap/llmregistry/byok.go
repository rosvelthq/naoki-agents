package llmregistry

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	anthropicllm "naokiagents/service/adapters/llmclient/anthropic"
	deepseekllm "naokiagents/service/adapters/llmclient/deepseek"
	geminillm "naokiagents/service/adapters/llmclient/gemini"
	openaillm "naokiagents/service/adapters/llmclient/openai"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/llmcredential"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/retry"
)

type byokState struct {
	repo  output.LLMOrgCredentialRepository
	keys  interfaces.OrgKeysService
	mu    sync.RWMutex
	cache map[string]cachedOrgClient // by credential id
}

// cachedOrgClient is rebuilt when the credential row changes (new key, re-verify).
type cachedOrgClient struct {
	updatedAt time.Time
	client    output.LLMClient
}

type byokCredential struct {
	credential llmcredential.Credential
	orgID      string
}

func (r *Registry) WithBYOK(repo output.LLMOrgCredentialRepository, keys interfaces.OrgKeysService) *Registry {
	if repo == nil || keys == nil {
		r.byok = nil
		return r
	}
	r.byok = &byokState{repo: repo, keys: keys, cache: map[string]cachedOrgClient{}}
	return r
}

func (r *Registry) BuildOrgClient(provider llmcredential.Provider, apiKey, baseURL string) (output.LLMClient, error) {
	switch provider {
	case llmcredential.ProviderOpenAI:
		cfg := openaillm.DefaultConfig()
		cfg.APIKey = apiKey
		if baseURL != "" {
			cfg.BaseURL = baseURL
		}
		return openaillm.New(cfg)
	case llmcredential.ProviderAnthropic:
		cfg := anthropicllm.DefaultConfig()
		cfg.APIKey = apiKey
		if baseURL != "" {
			cfg.BaseURL = baseURL
		}
		return anthropicllm.New(cfg)
	case llmcredential.ProviderGemini:
		cfg := geminillm.DefaultConfig()
		cfg.APIKey = apiKey
		cfg.Caps = geminiCapsFromCatalog(r.pricing)
		if baseURL != "" {
			cfg.BaseURL = baseURL
		}
		return geminillm.New(cfg)
	case llmcredential.ProviderDeepSeek:
		cfg := deepseekllm.DefaultConfig()
		cfg.APIKey = apiKey
		if baseURL != "" {
			cfg.BaseURL = baseURL
		}
		return deepseekllm.New(cfg)
	case llmcredential.ProviderOpenAICompatible:
		cfg := openaillm.DefaultConfig()
		cfg.APIKey = apiKey
		cfg.BaseURL = baseURL
		return openaillm.NewWithHTTPClient(cfg, r.customEndpointHTTPClient())
	default:
		return nil, fmt.Errorf("unsupported BYOK provider %q", provider)
	}
}

func (r *Registry) customEndpointHTTPClient() *http.Client {
	if r.customHTTPClient != nil {
		return r.customHTTPClient()
	}
	return retry.NewSSRFGuardedHTTPClient()
}

func (r *Registry) byokClient(ctx context.Context, model string) (output.LLMClient, *byokCredential, bool, error) {
	state := r.byok
	orgID := input.OrganizationIDFromContext(ctx)
	if state == nil || orgID == "" {
		return nil, nil, false, nil
	}
	route, err := RouteProviderForModel(model)
	if err != nil {
		return nil, nil, false, err
	}
	provider := r.providerForRoute(route)
	if !provider.IsValid() {
		return nil, nil, false, nil
	}
	client, credential, found, err := r.byokClientForProvider(ctx, orgID, provider)
	if err != nil || !found || provider != llmcredential.ProviderOpenAICompatible {
		return client, credential, found, err
	}
	if !customModelDeclared(credential.credential.Models, APIModelID(model)) {
		return nil, credential, true, fmt.Errorf("%w: custom model is not declared", output.ErrLLMProviderNotConfigured)
	}
	return client, credential, true, nil
}

func (r *Registry) byokClientForProvider(ctx context.Context, orgID string, provider llmcredential.Provider) (output.LLMClient, *byokCredential, bool, error) {
	state := r.byok
	if state == nil || orgID == "" || !provider.IsValid() {
		return nil, nil, false, nil
	}
	credential, err := state.repo.GetByProvider(ctx, orgID, provider)
	if err != nil {
		return nil, nil, false, fmt.Errorf("resolve organization LLM credential: %w", err)
	}
	// Any stored credential wins, failing ones included: the org chose its own
	// key, so a broken key fails the call instead of falling back to ours.
	if credential == nil {
		return nil, nil, false, nil
	}
	selected := &byokCredential{credential: *credential, orgID: orgID}
	state.mu.RLock()
	cached, ok := state.cache[credential.ID]
	state.mu.RUnlock()
	if ok && cached.updatedAt.Equal(credential.UpdatedAt) {
		return cached.client, selected, true, nil
	}
	secret, err := state.keys.Open(ctx, orgID, credential.SealedSecret)
	if err != nil {
		return nil, selected, true, fmt.Errorf("open organization LLM credential: %w", err)
	}
	defer func() {
		for i := range secret {
			secret[i] = 0
		}
	}()
	client, err := r.BuildOrgClient(provider, string(secret), credential.BaseURL)
	if err != nil {
		return nil, selected, true, fmt.Errorf("build organization LLM client: %w", err)
	}
	state.mu.Lock()
	state.cache[credential.ID] = cachedOrgClient{updatedAt: credential.UpdatedAt, client: client}
	state.mu.Unlock()
	return client, selected, true, nil
}

type fixedRouteBYOKClient struct {
	registry *Registry
	route    string
	platform output.LLMClient
}

func (c fixedRouteBYOKClient) Complete(ctx context.Context, messages []output.LLMMessage, opts output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	client, credential, found, err := c.registry.byokClientForProvider(ctx, input.OrganizationIDFromContext(ctx), c.registry.providerForRoute(c.route))
	if err != nil {
		return output.LLMCompleteResult{}, err
	}
	if !found {
		return c.platform.Complete(ctx, messages, opts)
	}
	result, err := client.Complete(ctx, messages, opts)
	result.Usage.CredentialSource = output.CredentialSourceOrg
	return result, c.registry.handleBYOKError(ctx, credential, err)
}

func (c fixedRouteBYOKClient) SendMessage(ctx context.Context, messages []output.LLMMessage, tools []output.ToolSchema, opts output.LLMSendOptions) (output.LLMSendResponse, error) {
	client, credential, found, err := c.registry.byokClientForProvider(ctx, input.OrganizationIDFromContext(ctx), c.registry.providerForRoute(c.route))
	if err != nil {
		return output.LLMSendResponse{}, err
	}
	if !found {
		return c.platform.SendMessage(ctx, messages, tools, opts)
	}
	result, err := client.SendMessage(ctx, messages, tools, opts)
	result.Usage.CredentialSource = output.CredentialSourceOrg
	return result, c.registry.handleBYOKError(ctx, credential, err)
}

func (c fixedRouteBYOKClient) ModelLimits(model string) output.ModelLimits {
	return c.platform.ModelLimits(model)
}

func (r *Registry) handleBYOKError(ctx context.Context, selected *byokCredential, err error) error {
	if err == nil || selected == nil {
		return err
	}
	if !errors.Is(err, output.ErrLLMUnauthorized) {
		return err
	}
	_ = r.byok.repo.SetVerification(context.WithoutCancel(ctx), selected.orgID, selected.credential.ID,
		llmcredential.StatusFailing, nil, "credential rejected by provider")
	return &output.ErrBYOKCredentialFailed{Provider: string(selected.credential.Provider), Label: selected.credential.Label, Err: err}
}

func (r *Registry) providerForRoute(route string) llmcredential.Provider {
	if strings.EqualFold(strings.TrimSpace(route), "custom") {
		return llmcredential.ProviderOpenAICompatible
	}
	provider := llmcredential.Provider(strings.ToLower(strings.TrimSpace(route)))
	if provider.IsValid() {
		return provider
	}
	r.mu.RLock()
	configured := r.providers[route]
	if configured == "" {
		configured = r.providers[CanonicalConnectionID(route)]
	}
	r.mu.RUnlock()
	return llmcredential.Provider(configured)
}

func customModelDeclared(models []string, model string) bool {
	for _, declared := range models {
		if declared == model {
			return true
		}
	}
	return false
}

func (r *Registry) canBYOKModel(model string) bool {
	if r.byok == nil {
		return false
	}
	route, err := RouteProviderForModel(model)
	return err == nil && r.providerForRoute(route).IsValid()
}

func (c strictRoutingClient) UsesOrgCredential(ctx context.Context, model string) (bool, error) {
	state := c.registry.byok
	orgID := input.OrganizationIDFromContext(ctx)
	if state == nil || orgID == "" {
		return false, nil
	}
	route, err := RouteProviderForModel(model)
	if err != nil {
		return false, err
	}
	provider := c.registry.providerForRoute(route)
	if !provider.IsValid() {
		return false, nil
	}
	credential, err := state.repo.GetByProvider(ctx, orgID, provider)
	if err != nil {
		return false, err
	}
	return credential != nil, nil
}

func byokProvider(adapter, id string) string {
	switch strings.ToLower(strings.TrimSpace(adapter)) {
	case "gemini", "gemini_native":
		return string(llmcredential.ProviderGemini)
	case "anthropic", "anthropic_messages":
		return string(llmcredential.ProviderAnthropic)
	case "deepseek":
		return string(llmcredential.ProviderDeepSeek)
	case "openai", "openai_compat":
		if CanonicalConnectionID(id) == "DEEPSEEK" {
			return string(llmcredential.ProviderDeepSeek)
		}
		return string(llmcredential.ProviderOpenAI)
	}
	return ""
}

var _ output.OrgLLMClientFactory = (*Registry)(nil)
var _ output.OrgLLMCredentialRouter = strictRoutingClient{}
