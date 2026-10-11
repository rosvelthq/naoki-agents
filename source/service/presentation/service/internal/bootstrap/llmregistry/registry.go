// Package llmregistry adapts host appvars configuration to services/llm.
package llmregistry

import (
	"errors"
	"strings"
	"time"

	platformllm "naokiagents/platform/llm"
	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/presentation/service/internal/bootstrap/env"
	servicellm "naokiagents/services/llm"
	"naokiagents/services/llm/router"
)

type Registry struct {
	router  *router.Router
	pricing output.LLMPricingCatalog
}

func NewFromEnv(pricing ...output.LLMPricingCatalog) *Registry {
	r := &Registry{}
	if len(pricing) > 0 {
		r.pricing = pricing[0]
	}
	r.router = router.New(connectionsFromEnv(), catalog{pricing: r.pricing})
	return r
}

func (r *Registry) ReloadFromEnv() { r.router.Reload(connectionsFromEnv()) }

func (r *Registry) ClientForModel(model string) output.LLMClient {
	return r.router.ClientForModel(model)
}
func (r *Registry) Client(provider string) output.LLMClient { return r.router.Client(provider) }
func (r *Registry) ClientIfConfigured(provider string) (output.LLMClient, bool) {
	return r.router.ClientIfConfigured(provider)
}
func (r *Registry) IsDeclared(provider string) bool { return r.router.IsDeclared(provider) }

type LLMClient = servicellm.StrictClient

func (r *Registry) StrictRoutingClient() LLMClient { return r.router.StrictRoutingClient() }

func connectionsFromEnv() []servicellm.Connection {
	connections := make([]servicellm.Connection, 0)
	for _, connectionID := range splitCSV(env.GetString("EXTERNALS:LLMS_ENUM").Default("")) {
		id := router.CanonicalConnectionID(connectionID)
		if id == "" || id == "MODELS" || id == "ENUM" {
			continue
		}
		adapter := connectionVar(id, "ADAPTER", "")
		connection := servicellm.Connection{
			ID:           id,
			Adapter:      adapter,
			APIKey:       connectionVar(id, "API_KEY", ""),
			BaseURL:      connectionVar(id, "BASE_URL", ""),
			DefaultModel: connectionDefaultModel(id, ""),
			Project:      connectionVar(id, "PROJECT", ""),
			Location:     connectionVar(id, "LOCATION", ""),
			AccessToken:  connectionVar(id, "ACCESS_TOKEN", ""),
		}
		if (strings.EqualFold(adapter, "gemini_native") || strings.EqualFold(adapter, "gemini")) && connection.APIKey == "" {
			connection.APIKey = variable("EXTERNALS:LLMS:"+id+":API_KEY", "EXTERNALS:GEMINI:API_KEY", "")
		}
		connections = append(connections, connection)
	}

	connections = append(connections,
		legacyConnection("deepseek", "deepseek", "DEEPSEEK", "https://api.deepseek.com", "deepseek-v4-flash"),
		legacyConnection("openai", "openai", "OPENAI", "https://api.openai.com/v1", "gpt-4o"),
		legacyConnection("anthropic", "anthropic", "ANTHROPIC", "https://api.anthropic.com", "claude-sonnet-4-6"),
		servicellm.Connection{
			ID: "gemini", Adapter: "gemini_native", Legacy: true,
			APIKey:  variable("EXTERNALS:LLMS:GEMINI:API_KEY", "EXTERNALS:GEMINI:API_KEY", ""),
			BaseURL: connectionVar("GEMINI", "BASE_URL", ""), DefaultModel: connectionDefaultModel("GEMINI", ""),
			Project: connectionVar("GEMINI", "PROJECT", ""), Location: connectionVar("GEMINI", "LOCATION", ""),
			AccessToken: connectionVar("GEMINI", "ACCESS_TOKEN", ""),
		},
	)
	return connections
}

func legacyConnection(id, adapter, vendor, defaultBaseURL, defaultModel string) servicellm.Connection {
	return servicellm.Connection{
		ID: id, Adapter: adapter, Legacy: true,
		APIKey:       variable("EXTERNALS:LLMS:"+vendor+":API_KEY", "EXTERNALS:"+vendor+":API_KEY", ""),
		BaseURL:      defaultString(variable("EXTERNALS:LLMS:"+vendor+":BASE_URL", "EXTERNALS:"+vendor+":BASE_URL", ""), defaultBaseURL),
		DefaultModel: defaultModelVar(vendor, defaultModel),
	}
}

func connectionVar(connection, property, fallback string) string {
	key := "EXTERNALS:LLMS:" + router.CanonicalConnectionID(connection) + ":" + strings.ToUpper(property)
	if value := strings.TrimSpace(env.GetString(key).Default("")); value != "" {
		return value
	}
	return fallback
}

func connectionDefaultModel(connection, fallback string) string {
	if value := connectionVar(connection, "DEFAULT_MODEL", ""); value != "" {
		return value
	}
	if value := connectionVar(connection, "MODEL", ""); value != "" {
		return value
	}
	return fallback
}

func defaultModelVar(vendor, fallback string) string {
	vendor = router.CanonicalConnectionID(vendor)
	if value := strings.TrimSpace(env.GetString("EXTERNALS:LLMS:" + vendor + ":DEFAULT_MODEL").Default("")); value != "" {
		return value
	}
	return variable("EXTERNALS:LLMS:"+vendor+":MODEL", "EXTERNALS:"+vendor+":MODEL", fallback)
}

func variable(primary, legacy, fallback string) string {
	if value := strings.TrimSpace(env.GetString(primary).Default("")); value != "" {
		return value
	}
	return strings.TrimSpace(env.GetString(legacy).Default(fallback))
}

func defaultString(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

func splitCSV(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	connections := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			connections = append(connections, part)
		}
	}
	return connections
}

type catalog struct{ pricing output.LLMPricingCatalog }

func (c catalog) ModelLimits(model string) servicellm.CatalogModelLimits {
	if c.pricing == nil {
		return servicellm.CatalogModelLimits{}
	}
	contextWindow, err := c.pricing.ModelLimits(model, time.Now().UTC())
	switch {
	case err == nil:
		return servicellm.CatalogModelLimits{ContextWindow: contextWindow, Available: true}
	case errors.Is(err, appvars.ErrCatalogMiss):
		return servicellm.CatalogModelLimits{}
	default:
		return servicellm.CatalogModelLimits{Rejected: true}
	}
}

func (c catalog) ReasoningDefault(model string) (string, bool) {
	if c.pricing == nil || !c.ModelLimits(model).Available {
		return "", false
	}
	return c.pricing.ModelCapabilities(model, time.Now().UTC()).ReasoningDefault(), true
}

var _ platformllm.Client = (LLMClient)(nil)
