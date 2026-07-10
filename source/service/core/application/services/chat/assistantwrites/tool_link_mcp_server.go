package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	mcplink "naokiagents/service/core/application/usecases/projects/resources/mcpservers/link"
	"naokiagents/service/core/ports/output"
)

const linkMCPServerName = "naoki_link_mcp_server"

type linkMCPServerTool struct {
	toolBinding
}

func (t *linkMCPServerTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: linkMCPServerName,
		Description: "Make an MCP server connection available to one specific project. " +
			"Use this to share a connection with select projects instead of all of them. " +
			"You do not need this if the connection is already set to be available in every project.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"name":       {Type: definition.SchemaString, Description: "Name of the MCP connection."},
				"project_id": {Type: definition.SchemaString, Description: "UUID of the project to share the connection with."},
			},
			Required:             []string{"name", "project_id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *linkMCPServerTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			Name      string `json:"name"`
			ProjectID string `json:"project_id"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.Name == "" || a.ProjectID == "" {
			return toolFeedback("%s: `name` and `project_id` are required", linkMCPServerName)
		}
		if _, err := t.svc.deps.LinkMCPServer.Execute(ctx, mcplink.Command{
			Name:      a.Name,
			ProjectID: a.ProjectID,
		}); err != nil {
			return toolFeedback("%s: %v", linkMCPServerName, err)
		}
		return fmt.Sprintf("Linked MCP connection %q to project %s.", a.Name, a.ProjectID), nil
	})
}

func (t *linkMCPServerTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Name string `json:"name"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return linkMCPServerName
	}
	if name := truncateHuman(a.Name); name != "" {
		return name
	}
	return linkMCPServerName
}
