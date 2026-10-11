// Package llm defines the configuration and catalog ports shared by LLM
// provider routing. Provider request and response types live in platform/llm.
package llm

import platformllm "naokiagents/platform/llm"

// Connection is one configured provider connection. The host owns reading and
// normalizing configuration values before constructing these values.
type Connection struct {
	ID           string
	Adapter      string
	APIKey       string
	BaseURL      string
	DefaultModel string
	Project      string
	Location     string
	AccessToken  string
	Legacy       bool
}

// CatalogModelLimits is the catalog's routing-relevant view of a model.
// Available distinguishes an unpriced model from a configured limit; Rejected
// preserves the host policy for inactive or ambiguous catalog records.
type CatalogModelLimits struct {
	ContextWindow int
	Available     bool
	Rejected      bool
}

// Catalog supplies the routing information that comes from the host's model
// catalog. It deliberately excludes prices and product attribution.
type Catalog interface {
	ModelLimits(model string) CatalogModelLimits
	ReasoningDefault(model string) (string, bool)
}

// StrictClient routes a request by its model and validates the route before a
// caller starts streaming.
type StrictClient interface {
	platformllm.Client
	PreflightModel(model string) error
}

// Router is the LLM connection-routing contract exposed to hosts.
type Router interface {
	ClientForModel(model string) platformllm.Client
	Client(provider string) platformllm.Client
	ClientIfConfigured(provider string) (platformllm.Client, bool)
	IsDeclared(provider string) bool
	StrictRoutingClient() StrictClient
	Reload(connections []Connection)
}
