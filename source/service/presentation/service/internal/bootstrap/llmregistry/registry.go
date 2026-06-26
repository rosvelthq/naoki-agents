// Package llmregistry wires every configured LLM adapter at startup and
// resolves the client for a provider name per agentic job.
package llmregistry

import (
	"context"
	"fmt"
	"os"
	"strings"

	anthropicllm "naokiagents/service/adapters/llmclient/anthropic"
	deepseekllm "naokiagents/service/adapters/llmclient/deepseek"
	geminillm "naokiagents/service/adapters/llmclient/gemini"
	llmmock "naokiagents/service/adapters/llmclient/mock"
	openaillm "naokiagents/service/adapters/llmclient/openai"
	"naokiagents/service/core/ports/output"
)

// Registry holds one [output.LLMClient] per provider name (deepseek, openai, …).
type Registry struct {
	byName map[string]output.LLMClient
	mock   output.LLMClient
}

// NewFromEnv registers all providers whose API keys are present.
func NewFromEnv() *Registry {
	r := &Registry{
		byName: make(map[string]output.LLMClient),
		mock:   llmmock.New(),
	}
	r.register("deepseek", func() (output.LLMClient, bool) {
		cfg, ok := deepseekllm.ConfigFromEnv()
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
	r.register("openai", func() (output.LLMClient, bool) {
		cfg, ok := openaillm.ConfigFromEnv()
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
	r.register("anthropic", func() (output.LLMClient, bool) {
		cfg, ok := anthropicllm.ConfigFromEnv()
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
	r.register("gemini", func() (output.LLMClient, bool) {
		cfg, ok := geminillm.ConfigFromEnv()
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
	return r
}

func (r *Registry) register(name string, build func() (output.LLMClient, bool)) {
	if c, ok := build(); ok {
		r.byName[name] = c
	}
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
	if c, ok := r.byName[name]; ok {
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
	c, ok := r.byName[name]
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
	return client.SendMessage(ctx, msgs, tools, output.LLMSendOptions{
		Model:          opts.Model,
		Temperature:    opts.Temperature,
		MaxTokens:      opts.MaxTokens,
		ReusablePrefix: opts.ReusablePrefix,
		OnContentDelta: onDelta,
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
	provider, ok := StrictProviderForModel(model)
	if !ok {
		return nil, fmt.Errorf("%w: unknown model provider", output.ErrLLMUnknownProvider)
	}
	client, ok := c.registry.ClientIfConfigured(provider)
	if !ok {
		return nil, fmt.Errorf("%w: %s", output.ErrLLMProviderNotConfigured, provider)
	}
	return client, nil
}
