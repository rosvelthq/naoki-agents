// Package mock is an in-memory [output.MCPProvider] for dev/CI: a fixed
// tool catalog plus canned responses, no network. Used by service/use
// case tests and the e2e harness. Mirrors the llmclient/mock pattern.
package mock

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/ports/output"
)

// Tool is one canned tool: its descriptor plus the result CallTool
// returns for it.
type Tool struct {
	Descriptor output.MCPToolDescriptor
	Result     output.MCPToolResult
}

// Provider serves a per-server catalog keyed by endpoint URL. Servers not
// in the catalog return an empty tool list and a "tool not found" error
// on call, matching a reachable-but-empty server.
type Provider struct {
	// Catalog maps endpoint URL → tools. When nil, every server is empty.
	Catalog map[string][]Tool
	// ListErr, when set, makes ListTools fail (simulates transport error).
	ListErr error
}

var _ output.MCPProvider = (*Provider)(nil)

// New returns a Provider with an empty catalog.
func New() *Provider {
	return &Provider{Catalog: map[string][]Tool{}}
}

func (p *Provider) ListTools(_ context.Context, ep output.MCPServerEndpoint) ([]output.MCPToolDescriptor, error) {
	if p.ListErr != nil {
		return nil, p.ListErr
	}
	tools := p.Catalog[ep.URL]
	out := make([]output.MCPToolDescriptor, len(tools))
	for i, t := range tools {
		out[i] = t.Descriptor
	}
	return out, nil
}

func (p *Provider) CallTool(_ context.Context, ep output.MCPServerEndpoint, tool string, _ json.RawMessage) (output.MCPToolResult, error) {
	for _, t := range p.Catalog[ep.URL] {
		if t.Descriptor.Name == tool {
			return t.Result, nil
		}
	}
	return output.MCPToolResult{
		Content: fmt.Sprintf("tool %q not found on server %q", tool, ep.Name),
		IsError: true,
	}, nil
}
