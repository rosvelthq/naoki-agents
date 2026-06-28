package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	unlinkskill "naokiagents/service/core/application/usecases/organizations/resources/agents/unlinkskill"
	"naokiagents/service/core/ports/output"
)

const unlinkSkillName = "naoki_unlink_agent_skill"

type unlinkSkillTool struct {
	toolBinding
}

func (t *unlinkSkillTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        unlinkSkillName,
		Description: "Unlink a skill from an organization agent.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"agent_id": {Type: definition.SchemaString, Description: "Agent UUID."},
				"skill_id": {Type: definition.SchemaString, Description: "Skill UUID."},
			},
			Required:             []string{"agent_id", "skill_id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *unlinkSkillTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			AgentID string `json:"agent_id"`
			SkillID string `json:"skill_id"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.AgentID == "" || a.SkillID == "" {
			return toolFeedback("%s: `agent_id` and `skill_id` are required", unlinkSkillName)
		}
		if _, err := t.svc.deps.UnlinkSkill.Execute(ctx, unlinkskill.Command{
			OrganizationID: t.orgID,
			AgentID:        a.AgentID,
			SkillID:        a.SkillID,
		}); err != nil {
			return "", err
		}
		return fmt.Sprintf("Unlinked skill %s from agent %s.", a.SkillID, a.AgentID), nil
	})
}

func (t *unlinkSkillTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		AgentID string `json:"agent_id"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return unlinkSkillName
	}
	if id := truncateHuman(a.AgentID); id != "" {
		return id
	}
	return unlinkSkillName
}
