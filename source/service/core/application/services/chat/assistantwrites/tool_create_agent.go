package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	createagent "naokiagents/service/core/application/usecases/organizations/resources/agents/create"
	domorganization "naokiagents/service/core/domain/organization"
	"naokiagents/service/core/ports/output"
)

const createAgentName = "naoki_create_agent"

type createAgentTool struct {
	toolBinding
}

func (t *createAgentTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        createAgentName,
		Description: "Create an organization agent. Status defaults to ACTIVE.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"name":        {Type: definition.SchemaString, Description: "Agent name."},
				"description": {Type: definition.SchemaString, Description: "Agent description."},
				"status": {
					Type:        definition.SchemaString,
					Description: "ACTIVE or DISABLED. Defaults to ACTIVE.",
					Enum:        []any{string(domorganization.AgentStatusActive), string(domorganization.AgentStatusDisabled)},
				},
			},
			Required:             []string{"name"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *createAgentTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			Status      string `json:"status"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.Name == "" {
			return toolFeedback("%s: missing required `name` argument", createAgentName)
		}
		status := domorganization.AgentStatusActive
		if s := strings.TrimSpace(a.Status); s != "" {
			status = domorganization.AgentStatus(strings.ToUpper(s))
		}
		resp, err := t.svc.deps.CreateAgent.Execute(ctx, createagent.Command{
			OrganizationID: t.orgID,
			Name:           a.Name,
			Description:    a.Description,
			Status:         status,
		})
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Created agent %s (%q), status %s.", resp.Agent.ID, resp.Agent.Name, resp.Agent.Status), nil
	})
}

func (t *createAgentTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Name string `json:"name"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return createAgentName
	}
	if name := truncateHuman(a.Name); name != "" {
		return name
	}
	return createAgentName
}
