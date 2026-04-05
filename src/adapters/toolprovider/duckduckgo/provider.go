// Package ddg provides a web_search tool backed by DuckDuckGo HTML search.
// Free, no API key required.
package duckduckgo

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

var _ output.ToolProvider = (*Provider)(nil)

// Provider implements output.ToolProvider with a single web_search tool.
type Provider struct {
	tool    tool.Tool
	handler func(ctx context.Context, args json.RawMessage) (string, error)
}

// New creates a DuckDuckGo search provider.
func New() *Provider {
	return &Provider{
		tool:    SearchDefinition(),
		handler: newSearchHandler(ddgSearchURL),
	}
}

func (p *Provider) Execute(ctx context.Context, toolName string, args json.RawMessage) (ports.ToolResult, error) {
	if toolName != p.tool.Name {
		return ports.ToolResult{}, fmt.Errorf("unknown tool: %s", toolName)
	}
	output, err := p.handler(ctx, args)
	if err != nil {
		return ports.ToolResult{Success: false, Error: err.Error()}, nil
	}
	return ports.ToolResult{Success: true, Output: output}, nil
}

func (p *Provider) ListTools() []tool.Tool {
	return []tool.Tool{p.tool}
}
