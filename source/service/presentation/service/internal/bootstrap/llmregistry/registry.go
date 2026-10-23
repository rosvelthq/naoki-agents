// Package llmregistry wires configured LLM adapters at startup and resolves
// the client for a connection / provider name per agentic job.
package llmregistry

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	anthropicllm "naokiagents/service/adapters/llmclient/anthropic"
	deepseekllm "naokiagents/service/adapters/llmclient/deepseek"
	geminillm "naokiagents/service/adapters/llmclient/gemini"
	llmmock "naokiagents/service/adapters/llmclient/mock"
	openaillm "naokiagents/service/adapters/llmclient/openai"
	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

// Registry holds one [output.LLMClient] per connection / provider name.
type Registry struct {
	mu        sync.RWMutex
	byName    map[string]output.LLMClient
	declared  map[string]struct{}
	providers map[string]string
	mock      output.LLMClient
	pricing   output.LLMPricingCatalog
	byok      *byokState
	// customHTTPClient is test-only injection for a loopback httptest server.
	customHTTPClient func() *http.Client
	// googleTokenSource allows offline wiring tests; production uses Gemini ADC.
	googleTokenSource func(context.Context) (geminillm.TokenSource, error)
}

var _ output.LLMProviderAvailability = (*Registry)(nil)

// NewFromEnv registers all providers / connections available from env.
func NewFromEnv(pricing ...output.LLMPricingCatalog) *Registry {
	r := &Registry{
		mock: llmmock.New(),
	}
	if len(pricing) > 0 {
		r.pricing = pricing[0]
	}
	r.ReloadFromEnv()
	return r
}

// ReloadFromEnv rebuilds clients from the current appvars/env snapshot
// and swaps the complete registry under one lock.
func (r *Registry) ReloadFromEnv() {
	next := make(map[string]output.LLMClient)
	declared := map[string]struct{}{}
	providers := map[string]string{}
	for name := range knownProviders {
		declared[name] = struct{}{}
		declared[CanonicalConnectionID(name)] = struct{}{}
	}

	for _, conn := range splitCSV(env.GetString("EXTERNALS:LLMS_ENUM").Default("")) {
		id := CanonicalConnectionID(conn)
		if id == "" || id == "MODELS" || id == "ENUM" {
			continue
		}
		declared[id] = struct{}{}
		adapter := strings.ToLower(strings.TrimSpace(connectionVar(id, "ADAPTER", "")))
		if adapter == "" {
			fmt.Fprintf(os.Stderr, "llm connection %q declared without ADAPTER — skipped\n", id)
			continue
		}
		client, ok := r.buildConnection(id, adapter)
		if !ok {
			continue
		}
		next[id] = catalogLimitsClient{LLMClient: client, pricing: r.pricing}
		providers[id] = byokProvider(adapter, id)
	}

	// Legacy vendor boot (process env / EXTERNALS:LLMS:{VENDOR}:*) when not
	// already registered under the same lowercase name from LLMS_ENUM.
	r.registerLegacy(next, "deepseek", func() (output.LLMClient, bool) {
		cfg := deepseekllm.DefaultConfig()
		cfg.APIKey = variable("EXTERNALS:LLMS:DEEPSEEK:API_KEY", "EXTERNALS:DEEPSEEK:API_KEY", "")
		cfg.BaseURL = variable("EXTERNALS:LLMS:DEEPSEEK:BASE_URL", "EXTERNALS:DEEPSEEK:BASE_URL", cfg.BaseURL)
		cfg.DefaultModel = defaultModelVar("DEEPSEEK", cfg.DefaultModel)
		cfg.Project = variable("EXTERNALS:LLMS:DEEPSEEK:PROJECT", "EXTERNALS:DEEPSEEK:PROJECT", "")
		cfg.Location = variable("EXTERNALS:LLMS:DEEPSEEK:LOCATION", "EXTERNALS:DEEPSEEK:LOCATION", "")
		if cfg.APIKey == "" && (cfg.Project == "" || cfg.Location == "") {
			return nil, false
		}
		c, err := r.newDeepSeek(cfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "deepseek init failed: %v\n", err)
			return nil, false
		}
		return c, true
	})
	r.registerLegacy(next, "openai", func() (output.LLMClient, bool) {
		cfg := openaillm.DefaultConfig()
		cfg.APIKey = variable("EXTERNALS:LLMS:OPENAI:API_KEY", "EXTERNALS:OPENAI:API_KEY", "")
		cfg.BaseURL = variable("EXTERNALS:LLMS:OPENAI:BASE_URL", "EXTERNALS:OPENAI:BASE_URL", cfg.BaseURL)
		cfg.DefaultModel = defaultModelVar("OPENAI", cfg.DefaultModel)
		if cfg.APIKey == "" {
			return nil, false
		}
		c, err := openaillm.New(cfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "openai init failed: %v\n", err)
			return nil, false
		}
		return c, true
	})
	r.registerLegacy(next, "anthropic", func() (output.LLMClient, bool) {
		cfg := anthropicllm.DefaultConfig()
		cfg.APIKey = variable("EXTERNALS:LLMS:ANTHROPIC:API_KEY", "EXTERNALS:ANTHROPIC:API_KEY", "")
		cfg.BaseURL = variable("EXTERNALS:LLMS:ANTHROPIC:BASE_URL", "EXTERNALS:ANTHROPIC:BASE_URL", cfg.BaseURL)
		cfg.DefaultModel = defaultModelVar("ANTHROPIC", cfg.DefaultModel)
		if cfg.APIKey == "" {
			return nil, false
		}
		c, err := anthropicllm.New(cfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "anthropic init failed: %v\n", err)
			return nil, false
		}
		return c, true
	})
	r.registerLegacy(next, "gemini", func() (output.LLMClient, bool) {
		return r.buildGeminiNative("GEMINI")
	})

	r.mu.Lock()
	r.byName = next
	r.declared = declared
	r.providers = providers
	r.mu.Unlock()
}

func (r *Registry) buildConnection(id, adapter string) (output.LLMClient, bool) {
	switch adapter {
	case "gemini_native", "gemini":
		return r.buildGeminiNative(id)
	case "openai_compat", "openai", "deepseek":
		return r.buildOpenAICompat(id, adapter)
	case "anthropic_messages", "anthropic":
		return buildAnthropic(id)
	case "mock":
		return llmmock.New(), true
	default:
		fmt.Fprintf(os.Stderr, "llm connection %q: unknown ADAPTER %q — skipped\n", id, adapter)
		return nil, false
	}
}

func (r *Registry) buildGeminiNative(id string) (output.LLMClient, bool) {
	cfg := geminillm.DefaultConfig()
	cfg.APIKey = connectionVar(id, "API_KEY", "")
	if cfg.APIKey == "" {
		cfg.APIKey = variable("EXTERNALS:LLMS:"+id+":API_KEY", "EXTERNALS:GEMINI:API_KEY", "")
	}
	cfg.BaseURL = connectionVar(id, "BASE_URL", cfg.BaseURL)
	cfg.DefaultModel = connectionDefaultModel(id, cfg.DefaultModel)
	cfg.Project = connectionVar(id, "PROJECT", "")
	cfg.Location = connectionVar(id, "LOCATION", "")
	cfg.AccessToken = connectionVar(id, "ACCESS_TOKEN", "")
	cfg.Caps = geminiCapsFromCatalog(r.pricing)
	if cfg.APIKey == "" && (cfg.Project == "" || cfg.Location == "") {
		return nil, false
	}
	c, err := geminillm.New(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gemini connection %q init failed: %v\n", id, err)
		return nil, false
	}
	return c, true
}

// geminiCapsFromCatalog prefers apv_llm_models.capabilities.reasoning.default.
// Catalog miss → DefaultCapabilities; present row with {} → omit thinking.
func geminiCapsFromCatalog(pricing output.LLMPricingCatalog) geminillm.CapabilityResolver {
	if pricing == nil {
		return geminillm.DefaultCapabilities
	}
	return geminillm.FuncCapabilities(func(model string) geminillm.ModelCapabilities {
		if _, err := pricing.ModelLimits(model, time.Now().UTC()); err != nil {
			return geminillm.DefaultCapabilities.Resolve(model)
		}
		if level := pricing.ModelCapabilities(model, time.Now().UTC()).ReasoningDefault(); level != "" {
			return geminillm.ModelCapabilities{ThinkingLevel: level}
		}
		return geminillm.ModelCapabilities{}
	})
}

func (r *Registry) buildOpenAICompat(id, adapter string) (output.LLMClient, bool) {
	// DeepSeek stays on the deepseek adapter (native D6 policy or Vertex MaaS)
	// even when ADAPTER is declared as openai_compat (D6).
	if strings.EqualFold(adapter, "deepseek") || CanonicalConnectionID(id) == "DEEPSEEK" {
		cfg := deepseekllm.DefaultConfig()
		cfg.APIKey = connectionVar(id, "API_KEY", "")
		cfg.BaseURL = connectionVar(id, "BASE_URL", cfg.BaseURL)
		cfg.DefaultModel = connectionDefaultModel(id, cfg.DefaultModel)
		cfg.Project = connectionVar(id, "PROJECT", "")
		cfg.Location = connectionVar(id, "LOCATION", "")
		if cfg.APIKey == "" && (cfg.Project == "" || cfg.Location == "") {
			return nil, false
		}
		c, err := r.newDeepSeek(cfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "openai_compat/deepseek %q init failed: %v\n", id, err)
			return nil, false
		}
		return c, true
	}
	cfg := openaillm.DefaultConfig()
	cfg.APIKey = connectionVar(id, "API_KEY", "")
	cfg.BaseURL = connectionVar(id, "BASE_URL", cfg.BaseURL)
	cfg.DefaultModel = connectionDefaultModel(id, cfg.DefaultModel)
	if cfg.APIKey == "" {
		return nil, false
	}
	c, err := openaillm.New(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "openai_compat %q init failed: %v\n", id, err)
		return nil, false
	}
	return c, true
}

func buildAnthropic(id string) (output.LLMClient, bool) {
	cfg := anthropicllm.DefaultConfig()
	cfg.APIKey = connectionVar(id, "API_KEY", "")
	cfg.BaseURL = connectionVar(id, "BASE_URL", cfg.BaseURL)
	cfg.DefaultModel = connectionDefaultModel(id, cfg.DefaultModel)
	if cfg.APIKey == "" {
		return nil, false
	}
	c, err := anthropicllm.New(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "anthropic connection %q init failed: %v\n", id, err)
		return nil, false
	}
	return c, true
}

func (r *Registry) registerLegacy(dst map[string]output.LLMClient, name string, build func() (output.LLMClient, bool)) {
	if _, exists := dst[name]; exists {
		return
	}
	if _, exists := dst[CanonicalConnectionID(name)]; exists {
		// Prefer the ENUM connection; also alias lowercase for legacy callers.
		dst[name] = dst[CanonicalConnectionID(name)]
		return
	}
	if c, ok := build(); ok {
		dst[name] = catalogLimitsClient{LLMClient: c, pricing: r.pricing}
	}
}

func connectionVar(connection, prop, fallback string) string {
	key := "EXTERNALS:LLMS:" + CanonicalConnectionID(connection) + ":" + strings.ToUpper(prop)
	if value := strings.TrimSpace(env.GetString(key).Default("")); value != "" {
		return value
	}
	return fallback
}

func connectionDefaultModel(connection, fallback string) string {
	if v := connectionVar(connection, "DEFAULT_MODEL", ""); v != "" {
		return v
	}
	if v := connectionVar(connection, "MODEL", ""); v != "" {
		return v
	}
	return fallback
}

func defaultModelVar(vendor, fallback string) string {
	v := CanonicalConnectionID(vendor)
	if value := strings.TrimSpace(env.GetString("EXTERNALS:LLMS:" + v + ":DEFAULT_MODEL").Default("")); value != "" {
		return value
	}
	return variable("EXTERNALS:LLMS:"+v+":MODEL", "EXTERNALS:"+v+":MODEL", fallback)
}

func splitCSV(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func variable(primary, legacy, fallback string) string {
	if value := strings.TrimSpace(env.GetString(primary).Default("")); value != "" {
		return value
	}
	return strings.TrimSpace(env.GetString(legacy).Default(fallback))
}

type catalogLimitsClient struct {
	output.LLMClient
	pricing output.LLMPricingCatalog
}

func (c catalogLimitsClient) ModelLimits(model string) output.ModelLimits {
	limits := c.LLMClient.ModelLimits(model)
	if c.pricing != nil {
		contextWindow, err := c.pricing.ModelLimits(model, time.Now().UTC())
		switch {
		case err == nil:
			limits.ContextWindow = contextWindow
		case errors.Is(err, appvars.ErrCatalogMiss):
			// Models absent from appvars have no context window from this executor.
		default:
			fmt.Fprintf(os.Stderr, "llm limits catalog rejected model %q: %v\n", model, err)
			return output.ModelLimits{}
		}
	}
	return limits
}

// ClientForModel resolves the adapter from model id and returns its client.
func (r *Registry) ClientForModel(model string) output.LLMClient {
	return r.Client(ProviderForModel(model))
}

// Client returns the adapter for provider/connection. Unknown → mock.
func (r *Registry) Client(provider string) output.LLMClient {
	c, ok := r.ClientIfConfigured(provider)
	if ok {
		if r.byok != nil && r.providerForRoute(provider).IsValid() {
			return fixedRouteBYOKClient{registry: r, route: provider, platform: c}
		}
		return c
	}
	name := strings.TrimSpace(provider)
	if name == "" {
		name = "deepseek"
	}
	fmt.Fprintf(os.Stderr, "LLM provider %q unavailable (no client or API key) — using mock\n", name)
	return r.mock
}

func (r *Registry) ClientIfConfigured(provider string) (output.LLMClient, bool) {
	name := strings.TrimSpace(provider)
	if name == "" {
		return nil, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if c, ok := r.byName[name]; ok {
		return c, true
	}
	if c, ok := r.byName[strings.ToLower(name)]; ok {
		return c, true
	}
	if c, ok := r.byName[CanonicalConnectionID(name)]; ok {
		return c, true
	}
	return nil, false
}

// ProviderConfigured reports whether a platform client is configured for the
// provider or connection.
func (r *Registry) ProviderConfigured(provider string) bool {
	_, ok := r.ClientIfConfigured(provider)
	return ok
}

// IsDeclared reports whether connection/provider is known (ENUM or legacy).
func (r *Registry) IsDeclared(provider string) bool {
	name := strings.TrimSpace(provider)
	if name == "" {
		return false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if _, ok := r.declared[name]; ok {
		return true
	}
	if _, ok := r.declared[strings.ToLower(name)]; ok {
		return true
	}
	if _, ok := r.declared[CanonicalConnectionID(name)]; ok {
		return true
	}
	return false
}

// LLMClient is the registry-routed LLM contract: the standard output port plus
// an explicit PreflightModel hook so callers (chat send) can validate routing
// before opening a stream without runtime type assertions.
type LLMClient interface {
	output.LLMClient
	PreflightModel(ctx context.Context, model string) error
}

func (r *Registry) StrictRoutingClient() LLMClient {
	return strictRoutingClient{registry: r}
}

type strictRoutingClient struct {
	registry *Registry
}

func (c strictRoutingClient) PreflightModel(ctx context.Context, model string) error {
	if org, err := c.UsesOrgCredential(ctx, model); err != nil {
		return err
	} else if org {
		return nil
	}
	if _, err := c.clientForModel(model); err != nil {
		return err
	}
	return c.requirePricing(model)
}

func (c strictRoutingClient) requirePricing(model string) error {
	if c.registry.pricing == nil {
		return fmt.Errorf("%w: %s (catalog unavailable)", appvars.ErrModelNotPriced, model)
	}
	// Connection ids are routing aliases, not catalog identities. Preserve vendor
	// and release when supplied; otherwise price the API model id.
	catalogModel := model
	route, _ := RouteProviderForModel(model)
	if _, known := knownProviders[route]; !known {
		catalogModel = APIModelID(model)
	}
	if _, err := c.registry.pricing.QuoteLLMUsage(appvars.PriceInput{Model: catalogModel, At: time.Now().UTC()}); err != nil {
		return fmt.Errorf("%w: %s: %w", appvars.ErrModelNotPriced, model, err)
	}
	return nil
}

func (c strictRoutingClient) Complete(ctx context.Context, messages []output.LLMMessage, opts output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	client, credential, err := c.clientForContext(ctx, opts.Model)
	if err != nil {
		return output.LLMCompleteResult{}, err
	}
	opts.Model = APIModelID(opts.Model)
	result, err := client.Complete(ctx, messages, opts)
	if credential != nil {
		result.Usage.CredentialSource = output.CredentialSourceOrg
		err = c.registry.handleBYOKError(ctx, credential, err)
	}
	return result, err
}

func (c strictRoutingClient) SendMessage(ctx context.Context, msgs []output.LLMMessage, tools []output.ToolSchema, opts output.LLMSendOptions) (output.LLMSendResponse, error) {
	client, credential, err := c.clientForContext(ctx, opts.Model)
	if err != nil {
		return output.LLMSendResponse{}, err
	}
	opts.Model = APIModelID(opts.Model)
	onDelta := opts.OnContentDelta
	onToolStart := opts.OnToolCallStarted
	result, err := client.SendMessage(ctx, msgs, tools, output.LLMSendOptions{
		Model:             opts.Model,
		Temperature:       opts.Temperature,
		MaxTokens:         opts.MaxTokens,
		ReusablePrefix:    opts.ReusablePrefix,
		OnContentDelta:    onDelta,
		OnToolCallStarted: onToolStart,
	})
	if credential != nil {
		result.Usage.CredentialSource = output.CredentialSourceOrg
		err = c.registry.handleBYOKError(ctx, credential, err)
	}
	return result, err
}

func (c strictRoutingClient) ModelLimits(model string) output.ModelLimits {
	client, err := c.clientForModel(model)
	if err != nil {
		return output.ModelLimits{}
	}
	return client.ModelLimits(APIModelID(model))
}

func (c strictRoutingClient) clientForModel(model string) (output.LLMClient, error) {
	provider, err := RouteProviderForModel(model)
	if err != nil {
		return nil, err
	}
	client, ok := c.registry.ClientIfConfigured(provider)
	if ok {
		return client, nil
	}
	if hasStrictPrefix(model) && !c.registry.IsDeclared(provider) {
		return nil, fmt.Errorf("%w: %s", output.ErrLLMUnknownProvider, provider)
	}
	return nil, fmt.Errorf("%w: %s", output.ErrLLMProviderNotConfigured, provider)
}

func (c strictRoutingClient) clientForContext(ctx context.Context, model string) (output.LLMClient, *byokCredential, error) {
	client, credential, found, err := c.registry.byokClient(ctx, model)
	if err != nil {
		return nil, credential, err
	}
	if found {
		return client, credential, nil
	}
	client, err = c.clientForModel(model)
	if err == nil {
		err = c.requirePricing(model)
	}
	return client, nil, err
}

func (r *Registry) newDeepSeek(cfg deepseekllm.Config) (*deepseekllm.Client, error) {
	cfg.ReasoningDefault = func(model string) string {
		if r.pricing == nil {
			return ""
		}
		return r.pricing.ModelCapabilities(model, time.Now().UTC()).ReasoningDefault()
	}
	if cfg.APIKey == "" && cfg.Project != "" && cfg.Location != "" {
		if cfg.Location != "global" {
			return nil, fmt.Errorf("deepseek: Vertex MaaS requires location global")
		}
		factory := r.googleTokenSource
		if factory == nil {
			factory = geminillm.NewADCTokenSource
		}
		source, err := factory(context.Background())
		if err != nil {
			return nil, fmt.Errorf("deepseek: ADC: %w", err)
		}
		cfg.TokenSource = func() (string, error) {
			token, err := source.Token()
			if err != nil {
				return "", err
			}
			if token == nil {
				return "", fmt.Errorf("deepseek: nil OAuth token")
			}
			return token.AccessToken, nil
		}
	}
	return deepseekllm.New(cfg)
}
