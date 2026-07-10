package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	mcpunlink "naokiagents/service/core/application/usecases/projects/resources/mcpservers/unlink"
	"naokiagents/service/core/ports/output"
)

const unlinkMCPServerName = "naoki_unlink_mcp_server"

type unlinkMCPServerTool struct {
	toolBinding
}

func (t *unlinkMCPServerTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: unlinkMCPServerName,
		Description: "Stop sharing an MCP server connection with one specific project. " +
			"This only removes the link to that project; the connection itself and other projects are unaffected.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"name":       {Type: definition.SchemaString, Description: "Name of the MCP connection."},
				"project_id": {Type: definition.SchemaString, Description: "UUID of the project to unshare the connection from."},
			},
			Required:             []string{"name", "project_id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *unlinkMCPServerTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			Name      string `json:"name"`
			ProjectID string `json:"project_id"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.Name == "" || a.ProjectID == "" {
			return toolFeedback("%s: `name` and `project_id` are required", unlinkMCPServerName)
		}
		if _, err := t.svc.deps.UnlinkMCPServer.Execute(ctx, mcpunlink.Command{
			Name:      a.Name,
			ProjectID: a.ProjectID,
		}); err != nil {
			return "", err
		}
		return fmt.Sprintf("Unlinked MCP connection %q from project %s.", a.Name, a.ProjectID), nil
	})
}

func (t *unlinkMCPServerTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Name string `json:"name"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return unlinkMCPServerName
	}
	if name := truncateHuman(a.Name); name != "" {
		return name
	}
	return unlinkMCPServerName
}
