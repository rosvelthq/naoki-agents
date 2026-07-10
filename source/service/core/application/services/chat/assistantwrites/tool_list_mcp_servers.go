package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/services/currentorganization"
	mcplist "naokiagents/service/core/application/usecases/projects/resources/mcpservers/list"
	"naokiagents/service/core/ports/output"
)

const listMCPServersName = "naoki_list_mcp_servers"

// mcpConceptBlurb is the shared, plain-language explanation of MCP so the
// assistant can describe these tools to non-technical users. An MCP server is
// just a connection to an outside tool (e.g. a company wiki, a ticketing
// system, a search service) that the AI agents can then use while they work.
const mcpConceptBlurb = "An MCP server is a connection to an external tool the AI can use (for example a knowledge base, a search service, or an internal system). " +
	"Connections live at the organization level and can be shared in two ways: made available in the Rosvelt assistant, and/or made available to projects — either to every project at once or only to specific ones you link."

type listMCPServersTool struct {
	toolBinding
}

func (t *listMCPServersTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: listMCPServersName,
		Description: "List the organization's MCP server connections with their current settings (URL, whether enabled, sharing scope, linked projects, connection status). " +
			"Read-only. Call this before editing a connection so you can see its current configuration. " + mcpConceptBlurb,
		Parameters: definition.ToolSchema{
			Type:                 definition.SchemaObject,
			Properties:           map[string]*definition.ToolSchema{},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *listMCPServersTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, _ json.RawMessage) (string, error) {
		resp, err := t.svc.deps.ListMCPServers.Execute(ctx, mcplist.Command{
			OrganizationID: currentorganization.IDFromContext(ctx),
		})
		if err != nil {
			return "", err
		}
		if len(resp.Servers) == 0 {
			return "No MCP server connections configured. Use " + configureMCPServerName + " to add one.", nil
		}
		var b strings.Builder
		for _, s := range resp.Servers {
			state := "enabled"
			if !s.Enabled {
				state = "disabled"
			}
			fmt.Fprintf(&b, "%s  %s  [%s, %s]", s.Name, s.URL, state, s.Status)
			scopes := make([]string, 0, 3)
			if s.IsOrgScoped {
				scopes = append(scopes, "Rosvelt assistant")
			}
			if s.IsAllProjects {
				scopes = append(scopes, "all projects")
			} else if len(s.ProjectIDs) > 0 {
				scopes = append(scopes, fmt.Sprintf("%d linked project(s): %s", len(s.ProjectIDs), strings.Join(s.ProjectIDs, ", ")))
			}
			if len(scopes) > 0 {
				fmt.Fprintf(&b, " shared with: %s", strings.Join(scopes, "; "))
			}
			if s.Description != "" {
				fmt.Fprintf(&b, " — %s", s.Description)
			}
			b.WriteByte('\n')
		}
		return strings.TrimRight(b.String(), "\n"), nil
	})
}

func (t *listMCPServersTool) ToHumanString(_ output.LLMToolCall) string { return listMCPServersName }
