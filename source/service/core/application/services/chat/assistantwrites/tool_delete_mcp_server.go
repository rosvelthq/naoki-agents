package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	mcpdelete "naokiagents/service/core/application/usecases/projects/resources/mcpservers/delete"
	"naokiagents/service/core/ports/output"
)

const deleteMCPServerName = "naoki_delete_mcp_server"

type deleteMCPServerTool struct {
	toolBinding
}

func (t *deleteMCPServerTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: deleteMCPServerName,
		Description: "Delete an MCP server connection by name, removing it from the Rosvelt assistant and from every project. " +
			"Destructive and irreversible. Requires explicit user confirmation: call once to surface the confirmation, then again with confirm=true after the user agrees.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"name":    {Type: definition.SchemaString, Description: "Name of the connection to delete."},
				"confirm": {Type: definition.SchemaBoolean, Description: confirmDescription},
			},
			Required:             []string{"name"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *deleteMCPServerTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			Name    string `json:"name"`
			Confirm bool   `json:"confirm"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.Name == "" {
			return toolFeedback("%s: missing required `name` argument", deleteMCPServerName)
		}
		if msg, ok := confirmGate(a.Confirm, fmt.Sprintf("deleting MCP connection %q", a.Name)); !ok {
			return msg, nil
		}
		if _, err := t.svc.deps.DeleteMCPServer.Execute(ctx, mcpdelete.Command{Name: a.Name}); err != nil {
			return "", err
		}
		return fmt.Sprintf("Deleted MCP connection %q.", a.Name), nil
	})
}

func (t *deleteMCPServerTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Name string `json:"name"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return deleteMCPServerName
	}
	if name := truncateHuman(a.Name); name != "" {
		return name
	}
	return deleteMCPServerName
}
