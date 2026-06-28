package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	deleteagent "naokiagents/service/core/application/usecases/organizations/resources/agents/delete"
	"naokiagents/service/core/ports/output"
)

const deleteAgentName = "naoki_delete_agent"

type deleteAgentTool struct {
	toolBinding
}

func (t *deleteAgentTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        deleteAgentName,
		Description: "Delete an organization agent. Destructive and irreversible. Requires explicit user confirmation: call once to surface the confirmation, then again with confirm=true after the user agrees.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"agent_id": {Type: definition.SchemaString, Description: "Agent UUID."},
				"confirm":  {Type: definition.SchemaBoolean, Description: confirmDescription},
			},
			Required:             []string{"agent_id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *deleteAgentTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			AgentID string `json:"agent_id"`
			Confirm bool   `json:"confirm"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.AgentID == "" {
			return toolFeedback("%s: missing required `agent_id` argument", deleteAgentName)
		}
		if msg, ok := confirmGate(a.Confirm, fmt.Sprintf("deleting agent %s", a.AgentID)); !ok {
			return msg, nil
		}
		if _, err := t.svc.deps.DeleteAgent.Execute(ctx, deleteagent.Command{
			OrganizationID: t.orgID,
			AgentID:        a.AgentID,
		}); err != nil {
			return "", err
		}
		return fmt.Sprintf("Deleted agent %s.", a.AgentID), nil
	})
}

func (t *deleteAgentTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		AgentID string `json:"agent_id"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return deleteAgentName
	}
	if id := truncateHuman(a.AgentID); id != "" {
		return id
	}
	return deleteAgentName
}
