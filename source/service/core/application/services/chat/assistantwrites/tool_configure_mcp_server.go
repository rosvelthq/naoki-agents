package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	mcpupsert "naokiagents/service/core/application/usecases/projects/resources/mcpservers/upsert"
	"naokiagents/service/core/ports/output"
)

const configureMCPServerName = "naoki_configure_mcp_server"

// configureMCPServerTool creates a new MCP server connection or updates an
// existing one (matched by name). The underlying use case is a full upsert:
// every call replaces the stored configuration, so when editing you must first
// read the current settings (naoki_list_mcp_servers) and resend the fields you
// want to keep.
type configureMCPServerTool struct {
	toolBinding
}

func (t *configureMCPServerTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: configureMCPServerName,
		Description: "Create a new MCP server connection, or edit an existing one (matched by `name`). " +
			"This replaces the whole configuration, so to edit one field first call " + listMCPServersName + " and resend the other fields unchanged. " +
			"By default, new assistant-created connections are shared with the Rosvelt assistant and every project so later project agents can use them. " +
			"Override the sharing scope with `is_org_scoped` (available in the Rosvelt assistant) and `is_all_projects` (available in every project). " +
			"To share with only some projects, leave `is_all_projects` false and use " + linkMCPServerName + ". " + mcpConceptBlurb,
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"name":            {Type: definition.SchemaString, Description: "Short unique identifier for the connection: lowercase letters, digits and hyphens only (e.g. \"company-wiki\"). Reusing an existing name edits that connection."},
				"url":             {Type: definition.SchemaString, Description: "The connection's HTTPS endpoint URL (must start with https://)."},
				"description":     {Type: definition.SchemaString, Description: "Optional plain-language note about what this connection is for."},
				"enabled":         {Type: definition.SchemaBoolean, Description: "Whether the AI may use this connection. Defaults to true when creating.", Default: true},
				"is_org_scoped":   {Type: definition.SchemaBoolean, Description: "Make the connection available in the Rosvelt assistant (no project needed). Defaults to true for assistant-created connections.", Default: true},
				"is_all_projects": {Type: definition.SchemaBoolean, Description: "Make the connection available in every project at once (\"global\") so project agents and tickets can use it. Defaults to true for assistant-created connections; set false only when you will link specific projects.", Default: true},
				"headers": {
					Type:                 definition.SchemaObject,
					Description:          "Optional request headers sent to the endpoint, e.g. an API key or auth token as key→value. Values are stored encrypted and never shown back.",
					AdditionalProperties: definition.Ptr(true),
				},
			},
			Required:             []string{"name", "url"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *configureMCPServerTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			Name          string            `json:"name"`
			URL           string            `json:"url"`
			Description   string            `json:"description"`
			Enabled       *bool             `json:"enabled"`
			IsOrgScoped   *bool             `json:"is_org_scoped"`
			IsAllProjects *bool             `json:"is_all_projects"`
			Headers       map[string]string `json:"headers"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.Name == "" || a.URL == "" {
			return toolFeedback("%s: `name` and `url` are required", configureMCPServerName)
		}
		enabled := true
		if a.Enabled != nil {
			enabled = *a.Enabled
		}
		isOrgScoped := true
		if a.IsOrgScoped != nil {
			isOrgScoped = *a.IsOrgScoped
		}
		isAllProjects := true
		if a.IsAllProjects != nil {
			isAllProjects = *a.IsAllProjects
		}
		resp, err := t.svc.deps.UpsertMCPServer.Execute(ctx, mcpupsert.Command{
			Name:          a.Name,
			URL:           a.URL,
			Description:   a.Description,
			Enabled:       enabled,
			IsOrgScoped:   isOrgScoped,
			IsAllProjects: isAllProjects,
			Headers:       a.Headers,
		})
		if err != nil {
			return toolFeedback("%s: %v", configureMCPServerName, err)
		}
		return fmt.Sprintf("Saved MCP connection %q (%s, enabled=%t, rosvelt_assistant=%t, all_projects=%t).",
			resp.Name, resp.URL, resp.Enabled, resp.IsOrgScoped, resp.IsAllProjects), nil
	})
}

func (t *configureMCPServerTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Name string `json:"name"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return configureMCPServerName
	}
	if name := truncateHuman(a.Name); name != "" {
		return name
	}
	return configureMCPServerName
}
