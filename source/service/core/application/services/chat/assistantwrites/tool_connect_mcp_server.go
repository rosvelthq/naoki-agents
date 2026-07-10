package assistantwrites

import (
	"context"
	"encoding/json"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/services/currentorganization"
	mcpoauthstart "naokiagents/service/core/application/usecases/projects/capabilities/mcpoauth/start"
	"naokiagents/service/core/ports/output"
)

const connectMCPServerName = "naoki_connect_mcp_server"

// connectMCPServerTool starts the MCP server OAuth flow and surfaces an
// authorize URL to the user as a "Connect" button. Like naoki_connect_github
// it ends the turn: the workbench renders the button from the tool result, the
// user authorizes in a new tab, and then returns to the chat. Use this when a
// connection's status is "needs_authorization" (see naoki_list_mcp_servers).
type connectMCPServerTool struct {
	toolBinding
}

func (t *connectMCPServerTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: connectMCPServerName,
		Description: "Show the user a \"Connect\" button to authorize an MCP server. " +
			"Call this immediately after naoki_configure_mcp_server when setting up a new server, OR when " + listMCPServersName + " reports status \"needs_authorization\". " +
			"This ends your turn. When the user comes back after authorizing, do NOT call this again or re-check status — go straight to mcp_list_tools to start using the server.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"name": {Type: definition.SchemaString, Description: "Name of the MCP connection to authorize."},
			},
			Required:             []string{"name"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *connectMCPServerTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	if t.svc.deps.StartMCPOAuth == nil {
		return agentloopsvc.ToolOutput{Content: connectMCPServerName + ": MCP sign-in is not configured on this deployment."}, nil
	}
	var a struct {
		Name string `json:"name"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return agentloopsvc.ToolOutput{Content: err.Error()}, nil
	}
	if a.Name == "" {
		return agentloopsvc.ToolOutput{Content: connectMCPServerName + ": missing required `name` argument"}, nil
	}
	resp, err := t.svc.deps.StartMCPOAuth.Execute(ctx, mcpoauthstart.Command{
		AccountID:      t.accountID,
		OrganizationID: currentorganization.IDFromContext(ctx),
		Name:           a.Name,
	})
	if err != nil {
		return agentloopsvc.ToolOutput{Content: connectMCPServerName + ": " + err.Error()}, nil
	}
	payload, err := json.Marshal(map[string]any{
		"card":                 "mcp_connect",
		"url":                  resp.RedirectURL,
		"label":                "Connect " + a.Name,
		"authorization_server": resp.AuthorizationServer,
	})
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	// End the turn cleanly so the user can authorize; the workbench renders the
	// connect button from this tool result.
	return agentloopsvc.ToolOutput{
		Content:    string(payload),
		Abort:      true,
		StopReason: agentloopsvc.StopDone,
	}, nil
}

func (t *connectMCPServerTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Name string `json:"name"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return connectMCPServerName
	}
	if name := truncateHuman(a.Name); name != "" {
		return name
	}
	return connectMCPServerName
}
