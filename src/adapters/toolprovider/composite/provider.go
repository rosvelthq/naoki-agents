// Package composite combines multiple ToolProvider implementations into one.
package composite

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

var _ output.ToolProvider = (*Provider)(nil)

// Provider aggregates tools from multiple sub-providers.
type Provider struct {
	providers []output.ToolProvider
	index     map[string]output.ToolProvider
}

// New creates a composite provider from one or more sub-providers.
func New(providers ...output.ToolProvider) *Provider {
	idx := make(map[string]output.ToolProvider)
	for _, p := range providers {
		for _, t := range p.ListTools() {
			idx[t.Name] = p
		}
	}
	return &Provider{
		providers: providers,
		index:     idx,
	}
}

// Execute dispatches to the sub-provider that owns the named tool.
func (p *Provider) Execute(ctx context.Context, toolName string, args json.RawMessage) (ports.ToolResult, error) {
	provider, ok := p.index[toolName]
	if !ok {
		return ports.ToolResult{}, fmt.Errorf("unknown tool: %s", toolName)
	}
	return provider.Execute(ctx, toolName, args)
}

// ListTools returns all tools from all sub-providers.
func (p *Provider) ListTools() []tool.Tool {
	var all []tool.Tool
	for _, pr := range p.providers {
		all = append(all, pr.ListTools()...)
	}
	return all
}
