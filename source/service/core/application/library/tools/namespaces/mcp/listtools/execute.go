package listtools

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/application/library/tools/namespaces/mcp/internal/render"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

type toolView struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"input_schema,omitempty"`
}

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
		Server string `json:"server"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	if a.Server == "" {
		return core.Feedback("%s: missing required `server` argument", Name)
	}

	ep, err := t.servers.EndpointFor(ctx, t.orgID, t.projectID, a.Server)
	if err != nil {
		if errors.Is(err, interfaces.ErrMCPNeedsAuthorization) {
			return core.Feedback("MCP server %q requires authorization before it can be used", a.Server)
		}
		return t.unknownServer(ctx, a.Server)
	}

	tools, err := t.provider.ListTools(ctx, ep)
	if err != nil {
		return core.Feedback("%s", err.Error())
	}
	if len(tools) == 0 {
		return core.Result{Content: render.Untrusted(a.Server, "(no tools advertised)")}, nil
	}

	views := make([]toolView, len(tools))
	for i, td := range tools {
		views[i] = toolView{Name: td.Name, Description: td.Description, InputSchema: td.InputSchema}
	}
	b, err := json.Marshal(views)
	if err != nil {
		return core.Result{}, err
	}
	return core.Result{Content: render.Untrusted(a.Server, string(b))}, nil
}

// unknownServer lists valid server names so the model can retry.
func (t *Tool) unknownServer(ctx context.Context, server string) (core.Result, error) {
	infos, err := t.servers.ListForProject(ctx, t.orgID, t.projectID)
	if err != nil {
		return core.Feedback("MCP server %q not found", server)
	}
	names := make([]string, 0, len(infos))
	for _, s := range infos {
		names = append(names, s.Name)
	}
	if len(names) == 0 {
		return core.Feedback("MCP server %q not found; no servers are configured", server)
	}
	return core.Feedback("MCP server %q not found; valid servers: %s", server, strings.Join(names, ", "))
}
