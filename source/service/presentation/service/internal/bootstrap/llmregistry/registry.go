// Package llmregistry wires every configured LLM adapter at startup and
// resolves the client for a provider name per agentic job.
package llmregistry

import (
	"context"
	"errors"
	"fmt"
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

// Registry holds one [output.LLMClient] per provider name (deepseek, openai, …).
type Registry struct {
	mu      sync.RWMutex
	byName  map[string]output.LLMClient
	mock    output.LLMClient
	pricing output.LLMPricingCatalog
}

// NewFromEnv registers all providers whose API keys are present.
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

// ReloadFromEnv rebuilds provider clients from the current appvars/env snapshot
// and swaps the complete registry under one lock.
func (r *Registry) ReloadFromEnv() {
	next := make(map[string]output.LLMClient)
	r.register(next, "deepseek", func() (output.LLMClient, bool) {
		cfg := deepseekllm.DefaultConfig()
		cfg.APIKey = variable("EXTERNALS:LLMS:DEEPSEEK:API_KEY", "EXTERNALS:DEEPSEEK:API_KEY", "")
		cfg.BaseURL = variable("EXTERNALS:LLMS:DEEPSEEK:BASE_URL", "EXTERNALS:DEEPSEEK:BASE_URL", cfg.BaseURL)
		cfg.DefaultModel = variable("EXTERNALS:LLMS:DEEPSEEK:MODEL", "EXTERNALS:DEEPSEEK:MODEL", cfg.DefaultModel)
		ok := cfg.APIKey != ""
		if !ok {
			return nil, false
		}
		c, err := deepseekllm.New(cfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "deepseek init failed: %v\n", err)
			return nil, false
		}
		return c, true
	})
	r.register(next, "openai", func() (output.LLMClient, bool) {
		cfg := openaillm.DefaultConfig()
		cfg.APIKey = variable("EXTERNALS:LLMS:OPENAI:API_KEY", "EXTERNALS:OPENAI:API_KEY", "")
		cfg.BaseURL = variable("EXTERNALS:LLMS:OPENAI:BASE_URL", "EXTERNALS:OPENAI:BASE_URL", cfg.BaseURL)
		cfg.DefaultModel = variable("EXTERNALS:LLMS:OPENAI:MODEL", "EXTERNALS:OPENAI:MODEL", cfg.DefaultModel)
		ok := cfg.APIKey != ""
		if !ok {
			return nil, false
		}
		c, err := openaillm.New(cfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "openai init failed: %v\n", err)
			return nil, false
		}
		return c, true
	})
	r.register(next, "anthropic", func() (output.LLMClient, bool) {
		cfg := anthropicllm.DefaultConfig()
		cfg.APIKey = variable("EXTERNALS:LLMS:ANTHROPIC:API_KEY", "EXTERNALS:ANTHROPIC:API_KEY", "")
		cfg.BaseURL = variable("EXTERNALS:LLMS:ANTHROPIC:BASE_URL", "EXTERNALS:ANTHROPIC:BASE_URL", cfg.BaseURL)
		cfg.DefaultModel = variable("EXTERNALS:LLMS:ANTHROPIC:MODEL", "EXTERNALS:ANTHROPIC:MODEL", cfg.DefaultModel)
		ok := cfg.APIKey != ""
		if !ok {
			return nil, false
		}
		c, err := anthropicllm.New(cfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "anthropic init failed: %v\n", err)
			return nil, false
		}
		return c, true
	})
	r.register(next, "gemini", func() (output.LLMClient, bool) {
		cfg := geminillm.DefaultConfig()
		cfg.APIKey = variable("EXTERNALS:LLMS:GEMINI:API_KEY", "EXTERNALS:GEMINI:API_KEY", "")
		cfg.BaseURL = variable("EXTERNALS:LLMS:GEMINI:BASE_URL", "EXTERNALS:GEMINI:BASE_URL", cfg.BaseURL)
		cfg.DefaultModel = variable("EXTERNALS:LLMS:GEMINI:MODEL", "EXTERNALS:GEMINI:MODEL", cfg.DefaultModel)
		ok := cfg.APIKey != ""
		if !ok {
			return nil, false
		}
		c, err := geminillm.New(cfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gemini init failed: %v\n", err)
			return nil, false
		}
		return c, true
	})
	r.mu.Lock()
	r.byName = next
	r.mu.Unlock()
}

func (r *Registry) register(dst map[string]output.LLMClient, name string, build func() (output.LLMClient, bool)) {
	if c, ok := build(); ok {
		dst[name] = catalogLimitsClient{LLMClient: c, pricing: r.pricing}
	}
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

// Client returns the adapter for provider. Unknown or missing keys → mock.
func (r *Registry) Client(provider string) output.LLMClient {
	name := strings.ToLower(strings.TrimSpace(provider))
	if name == "" {
		name = "deepseek"
	}
	r.mu.RLock()
	c, ok := r.byName[name]
	r.mu.RUnlock()
	if ok {
		return c
	}
	fmt.Fprintf(os.Stderr, "LLM provider %q unavailable (no client or API key) — using mock\n", name)
	return r.mock
}

func (r *Registry) ClientIfConfigured(provider string) (output.LLMClient, bool) {
	name := strings.ToLower(strings.TrimSpace(provider))
	if name == "" {
		return nil, false
	}
	r.mu.RLock()
	c, ok := r.byName[name]
	r.mu.RUnlock()
	return c, ok
}

// LLMClient is the registry-routed LLM contract: the standard output port plus
// an explicit PreflightModel hook so callers (chat send) can validate routing
// before opening a stream without runtime type assertions.
type LLMClient interface {
	output.LLMClient
	PreflightModel(model string) error
}

func (r *Registry) StrictRoutingClient() LLMClient {
	return strictRoutingClient{registry: r}
}

type strictRoutingClient struct {
	registry *Registry
}

func (c strictRoutingClient) PreflightModel(model string) error {
	_, err := c.clientForModel(model)
	return err
}

func (c strictRoutingClient) Complete(ctx context.Context, messages []output.LLMMessage, opts output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	client, err := c.clientForModel(opts.Model)
	if err != nil {
		return output.LLMCompleteResult{}, err
	}
	opts.Model = APIModelID(opts.Model)
	return client.Complete(ctx, messages, opts)
}

func (c strictRoutingClient) SendMessage(ctx context.Context, msgs []output.LLMMessage, tools []output.ToolSchema, opts output.LLMSendOptions) (output.LLMSendResponse, error) {
	client, err := c.clientForModel(opts.Model)
	if err != nil {
		return output.LLMSendResponse{}, err
	}
	opts.Model = APIModelID(opts.Model)
	onDelta := opts.OnContentDelta
	onToolStart := opts.OnToolCallStarted
	return client.SendMessage(ctx, msgs, tools, output.LLMSendOptions{
		Model:             opts.Model,
		Temperature:       opts.Temperature,
		MaxTokens:         opts.MaxTokens,
		ReusablePrefix:    opts.ReusablePrefix,
		OnContentDelta:    onDelta,
		OnToolCallStarted: onToolStart,
	})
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
	if !ok {
		return nil, fmt.Errorf("%w: %s", output.ErrLLMProviderNotConfigured, provider)
	}
	return client, nil
}
