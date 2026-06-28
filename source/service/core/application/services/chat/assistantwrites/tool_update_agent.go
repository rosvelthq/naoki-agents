package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	updateagent "naokiagents/service/core/application/usecases/organizations/resources/agents/update"
	domorganization "naokiagents/service/core/domain/organization"
	"naokiagents/service/core/ports/output"
)

const updateAgentName = "naoki_update_agent"

type updateAgentTool struct {
	toolBinding
}

func (t *updateAgentTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        updateAgentName,
		Description: "Update an organization agent's name, description, or status. Only provided fields change.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"agent_id":    {Type: definition.SchemaString, Description: "Agent UUID."},
				"name":        {Type: definition.SchemaString, Description: "New name."},
				"description": {Type: definition.SchemaString, Description: "New description."},
				"status": {
					Type:        definition.SchemaString,
					Description: "ACTIVE or DISABLED.",
					Enum:        []any{string(domorganization.AgentStatusActive), string(domorganization.AgentStatusDisabled)},
				},
			},
			Required:             []string{"agent_id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *updateAgentTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			AgentID     string  `json:"agent_id"`
			Name        *string `json:"name"`
			Description *string `json:"description"`
			Status      *string `json:"status"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.AgentID == "" {
			return toolFeedback("%s: missing required `agent_id` argument", updateAgentName)
		}
		var status *domorganization.AgentStatus
		if a.Status != nil {
			s := domorganization.AgentStatus(strings.ToUpper(strings.TrimSpace(*a.Status)))
			status = &s
		}
		resp, err := t.svc.deps.UpdateAgent.Execute(ctx, updateagent.Command{
			OrganizationID: t.orgID,
			AgentID:        a.AgentID,
			Name:           a.Name,
			Description:    a.Description,
			Status:         status,
		})
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Updated agent %s (%q), status %s.", resp.Agent.ID, resp.Agent.Name, resp.Agent.Status), nil
	})
}

func (t *updateAgentTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		AgentID string `json:"agent_id"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return updateAgentName
	}
	if id := truncateHuman(a.AgentID); id != "" {
		return id
	}
	return updateAgentName
}
