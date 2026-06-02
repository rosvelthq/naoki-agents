// Package llmregistry wires every configured LLM adapter at startup and
// resolves the client for a provider name per agentic job.
package llmregistry

import (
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
