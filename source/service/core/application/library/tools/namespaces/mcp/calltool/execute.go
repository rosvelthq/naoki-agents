package calltool

import (
	"context"
	"encoding/json"
	"errors"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/application/library/tools/namespaces/mcp/internal/render"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	res, err := t.run(ctx, call.Arguments)
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	return core.ToToolOutput(res), nil
}

func (t *Tool) run(ctx context.Context, raw json.RawMessage) (core.Result, error) {
	if t.servers == nil || t.provider == nil {
		return core.Feedback("%s: MCP is not configured", Name)
	}
	var a struct {
		Server    string          `json:"server"`
		Tool      string          `json:"tool"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	if a.Server == "" || a.Tool == "" {
		return core.Feedback("%s: `server` and `tool` are required", Name)
	}

	ep, err := t.servers.EndpointFor(ctx, t.orgID, t.projectID, a.Server)
	if err != nil {
		if errors.Is(err, interfaces.ErrMCPNeedsAuthorization) {
			return core.Feedback("MCP server %q requires authorization before it can be used", a.Server)
		}
		return core.Feedback("MCP server %q not found or unavailable", a.Server)
	}

	result, err := t.provider.CallTool(ctx, ep, a.Tool, a.Arguments)
	if err != nil {
		return core.Feedback("%s", err.Error())
	}

	body := result.Content
	if result.IsError {
		body = "MCP tool error: " + body
	}
	return core.Result{Content: render.Untrusted(a.Server, body)}, nil
}
