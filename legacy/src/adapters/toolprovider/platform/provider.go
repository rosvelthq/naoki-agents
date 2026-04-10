package platform

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

var _ output.ToolProvider = (*Provider)(nil)

// ToolHandler processes a tool invocation and returns output text.
type ToolHandler func(ctx context.Context, args json.RawMessage) (string, error)

// Provider implements output.ToolProvider with platform tools.
type Provider struct {
	registry *tool.Registry
	handlers map[string]ToolHandler
	root     string
	runner   output.CommandRunner
}

// New creates a platform tool provider rooted at the given workspace path.
func New(workspaceRoot string, runner output.CommandRunner) *Provider {
	return &Provider{
		registry: tool.NewRegistry(),
		handlers: make(map[string]ToolHandler),
		root:     workspaceRoot,
		runner:   runner,
	}
}

// Register adds a tool definition and its handler.
func (p *Provider) Register(t tool.Tool, handler ToolHandler) error {
	if err := p.registry.Register(t); err != nil {
		return err
	}
	p.handlers[t.Name] = handler
	return nil
}

// Execute looks up and invokes the named tool.
func (p *Provider) Execute(ctx context.Context, toolName string, args json.RawMessage) (ports.ToolResult, error) {
	handler, ok := p.handlers[toolName]
	if !ok {
		return ports.ToolResult{}, fmt.Errorf("unknown tool: %s", toolName)
	}

	output, err := handler(ctx, args)
	if err != nil {
		return ports.ToolResult{
			Success: false,
			Error:   tool.FormatError(toolName, err),
		}, nil
	}
	return ports.ToolResult{
		Success: true,
		Output:  tool.TruncateOutput(output, tool.MaxToolOutputLen),
	}, nil
}

// ListTools returns all registered tool definitions.
func (p *Provider) ListTools() []tool.Tool {
	return p.registry.List()
}
