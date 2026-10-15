package listtools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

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
		Server string   `json:"server"`
		Names  []string `json:"names"`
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

	return core.Result{Content: render.Untrusted(a.Server, formatTools(tools, a.Names))}, nil
}

func formatTools(tools []output.MCPToolDescriptor, names []string) string {
	selected := tools
	if len(names) > 0 {
		want := make(map[string]bool, len(names))
		for _, name := range names {
			want[name] = true
		}
		selected = make([]output.MCPToolDescriptor, 0, len(names))
		for _, tool := range tools {
			if want[tool.Name] {
				selected = append(selected, tool)
			}
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "tools[%d,]{name,summary}:\n", len(selected))
	for _, tool := range selected {
		fmt.Fprintf(&b, "  %s,%s\n", core.TOONString(tool.Name), core.TOONString(toolSummary(tool.Description)))
	}
	if len(names) > 0 {
		fmt.Fprintf(&b, "schemas[%d,]{name,input_schema}:\n", len(selected))
		for _, tool := range selected {
			fmt.Fprintf(&b, "  %s,%s\n", core.TOONString(tool.Name), core.TOONString(string(tool.InputSchema)))
		}
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func toolSummary(description string) string {
	description = strings.TrimSpace(description)
	if end := strings.IndexAny(description, ".!?\n"); end >= 0 {
		description = description[:end+1]
	}
	return core.TruncateHuman(description, 120)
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
