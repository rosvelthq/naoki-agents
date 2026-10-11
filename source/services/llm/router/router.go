// Package router builds provider clients from host-supplied connections and
// resolves models to those connections.
package router

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"

	platformllm "naokiagents/platform/llm"
	servicellm "naokiagents/services/llm"
	anthropic "naokiagents/services/llm/providers/anthropic"
	deepseek "naokiagents/services/llm/providers/deepseek"
	gemini "naokiagents/services/llm/providers/gemini"
	mock "naokiagents/services/llm/providers/mock"
	openai "naokiagents/services/llm/providers/openai"
)

type Router struct {
	mu       sync.RWMutex
	byName   map[string]platformllm.Client
	declared map[string]struct{}
	mock     platformllm.Client
	catalog  servicellm.Catalog
}

var _ servicellm.Router = (*Router)(nil)

func New(connections []servicellm.Connection, catalog servicellm.Catalog) *Router {
	r := &Router{catalog: catalog, mock: mock.New()}
	r.Reload(connections)
	return r
}

// Reload rebuilds every configured client before atomically publishing the
// complete routing map.
func (r *Router) Reload(connections []servicellm.Connection) {
	next := make(map[string]platformllm.Client)
	declared := map[string]struct{}{}
	for name := range knownProviders {
		declared[name] = struct{}{}
		declared[CanonicalConnectionID(name)] = struct{}{}
	}

	for _, connection := range connections {
		if connection.Legacy {
			continue
		}
		id := CanonicalConnectionID(connection.ID)
		if id == "" || id == "MODELS" || id == "ENUM" {
			continue
		}
		declared[id] = struct{}{}
		connection.ID = id
		if strings.TrimSpace(connection.Adapter) == "" {
			fmt.Fprintf(os.Stderr, "llm connection %q declared without ADAPTER — skipped\n", id)
			continue
		}
		client, ok := r.buildConnection(connection)
		if ok {
			next[id] = catalogLimitsClient{Client: client, catalog: r.catalog}
		}
	}

	for _, connection := range connections {
		if !connection.Legacy {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(connection.ID))
		if name == "" {
			continue
		}
		if _, exists := next[name]; exists {
			continue
		}
		id := CanonicalConnectionID(name)
		if client, exists := next[id]; exists {
			next[name] = client
			continue
		}
		connection.ID = id
		client, ok := r.buildConnection(connection)
		if ok {
			next[name] = catalogLimitsClient{Client: client, catalog: r.catalog}
		}
	}

	r.mu.Lock()
	r.byName = next
	r.declared = declared
	r.mu.Unlock()
}

func (r *Router) buildConnection(connection servicellm.Connection) (platformllm.Client, bool) {
	adapter := strings.ToLower(strings.TrimSpace(connection.Adapter))
	switch adapter {
	case "gemini_native", "gemini":
		cfg := gemini.DefaultConfig()
		cfg.APIKey = connection.APIKey
		cfg.BaseURL = defaultString(connection.BaseURL, cfg.BaseURL)
		cfg.DefaultModel = defaultString(connection.DefaultModel, cfg.DefaultModel)
		cfg.Project = connection.Project
		cfg.Location = connection.Location
		cfg.AccessToken = connection.AccessToken
		cfg.Caps = geminiCapsFromCatalog(r.catalog)
		if cfg.APIKey == "" && (cfg.Project == "" || cfg.Location == "") {
			return nil, false
		}
		client, err := gemini.New(cfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gemini connection %q init failed: %v\n", connection.ID, err)
			return nil, false
		}
		return client, true
	case "openai_compat", "openai", "deepseek":
		if adapter == "deepseek" || CanonicalConnectionID(connection.ID) == "DEEPSEEK" {
			cfg := deepseek.DefaultConfig()
			cfg.APIKey = connection.APIKey
			cfg.BaseURL = defaultString(connection.BaseURL, cfg.BaseURL)
			cfg.DefaultModel = defaultString(connection.DefaultModel, cfg.DefaultModel)
			if cfg.APIKey == "" {
				return nil, false
			}
			client, err := deepseek.New(cfg)
			if err != nil {
				fmt.Fprintf(os.Stderr, "openai_compat/deepseek %q init failed: %v\n", connection.ID, err)
				return nil, false
			}
			return client, true
		}
		cfg := openai.DefaultConfig()
		cfg.APIKey = connection.APIKey
		cfg.BaseURL = defaultString(connection.BaseURL, cfg.BaseURL)
		cfg.DefaultModel = defaultString(connection.DefaultModel, cfg.DefaultModel)
		if cfg.APIKey == "" {
			return nil, false
		}
		client, err := openai.New(cfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "openai_compat %q init failed: %v\n", connection.ID, err)
			return nil, false
		}
		return client, true
	case "anthropic_messages", "anthropic":
		cfg := anthropic.DefaultConfig()
		cfg.APIKey = connection.APIKey
		cfg.BaseURL = defaultString(connection.BaseURL, cfg.BaseURL)
		cfg.DefaultModel = defaultString(connection.DefaultModel, cfg.DefaultModel)
		if cfg.APIKey == "" {
			return nil, false
		}
		client, err := anthropic.New(cfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "anthropic connection %q init failed: %v\n", connection.ID, err)
			return nil, false
		}
		return client, true
	case "mock":
		return mock.New(), true
	default:
		fmt.Fprintf(os.Stderr, "llm connection %q: unknown ADAPTER %q — skipped\n", connection.ID, connection.Adapter)
		return nil, false
	}
}

func defaultString(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

func geminiCapsFromCatalog(catalog servicellm.Catalog) gemini.CapabilityResolver {
	if catalog == nil {
		return gemini.DefaultCapabilities
	}
	return gemini.FuncCapabilities(func(model string) gemini.ModelCapabilities {
		limits := catalog.ModelLimits(model)
		if !limits.Available {
			return gemini.DefaultCapabilities.Resolve(model)
		}
		if level, ok := catalog.ReasoningDefault(model); ok && level != "" {
			return gemini.ModelCapabilities{ThinkingLevel: level}
		}
		return gemini.ModelCapabilities{}
	})
}

type catalogLimitsClient struct {
	platformllm.Client
	catalog servicellm.Catalog
}

func (c catalogLimitsClient) ModelLimits(model string) platformllm.ModelLimits {
	limits := c.Client.ModelLimits(model)
	if c.catalog == nil {
		return limits
	}
	catalogLimits := c.catalog.ModelLimits(model)
	if catalogLimits.Rejected {
		fmt.Fprintf(os.Stderr, "llm limits catalog rejected model %q\n", model)
		return platformllm.ModelLimits{}
	}
	if catalogLimits.Available {
		limits.ContextWindow = catalogLimits.ContextWindow
	}
	return limits
}

func (r *Router) ClientForModel(model string) platformllm.Client {
	return r.Client(ProviderForModel(model))
}

func (r *Router) Client(provider string) platformllm.Client {
	client, ok := r.ClientIfConfigured(provider)
	if ok {
		return client
	}
	name := strings.TrimSpace(provider)
	if name == "" {
		name = "deepseek"
	}
	fmt.Fprintf(os.Stderr, "LLM provider %q unavailable (no client or API key) — using mock\n", name)
	return r.mock
}

func (r *Router) ClientIfConfigured(provider string) (platformllm.Client, bool) {
	name := strings.TrimSpace(provider)
	if name == "" {
		return nil, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if client, ok := r.byName[name]; ok {
		return client, true
	}
	if client, ok := r.byName[strings.ToLower(name)]; ok {
		return client, true
	}
	client, ok := r.byName[CanonicalConnectionID(name)]
	return client, ok
}

func (r *Router) IsDeclared(provider string) bool {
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
	_, ok := r.declared[CanonicalConnectionID(name)]
	return ok
}

func (r *Router) StrictRoutingClient() servicellm.StrictClient {
	return strictRoutingClient{router: r}
}

type strictRoutingClient struct{ router *Router }

func (c strictRoutingClient) PreflightModel(model string) error {
	_, err := c.clientForModel(model)
	return err
}

func (c strictRoutingClient) Complete(ctx context.Context, messages []platformllm.Message, opts platformllm.CompleteOptions) (platformllm.CompleteResult, error) {
	client, err := c.clientForModel(opts.Model)
	if err != nil {
		return platformllm.CompleteResult{}, err
	}
	opts.Model = APIModelID(opts.Model)
	return client.Complete(ctx, messages, opts)
}

func (c strictRoutingClient) SendMessage(ctx context.Context, messages []platformllm.Message, tools []platformllm.ToolSchema, opts platformllm.SendOptions) (platformllm.SendResponse, error) {
	client, err := c.clientForModel(opts.Model)
	if err != nil {
		return platformllm.SendResponse{}, err
	}
	opts.Model = APIModelID(opts.Model)
	return client.SendMessage(ctx, messages, tools, opts)
}

func (c strictRoutingClient) ModelLimits(model string) platformllm.ModelLimits {
	client, err := c.clientForModel(model)
	if err != nil {
		return platformllm.ModelLimits{}
	}
	return client.ModelLimits(APIModelID(model))
}

func (c strictRoutingClient) clientForModel(model string) (platformllm.Client, error) {
	provider, err := RouteProviderForModel(model)
	if err != nil {
		return nil, err
	}
	client, ok := c.router.ClientIfConfigured(provider)
	if ok {
		return client, nil
	}
	if hasStrictPrefix(model) && !c.router.IsDeclared(provider) {
		return nil, fmt.Errorf("%w: %s", platformllm.ErrUnknownProvider, provider)
	}
	return nil, fmt.Errorf("%w: %s", platformllm.ErrProviderNotConfigured, provider)
}
