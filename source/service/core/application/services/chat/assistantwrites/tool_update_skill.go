package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	updateskill "naokiagents/service/core/application/usecases/organizations/resources/skills/update"
	"naokiagents/service/core/ports/output"
)

const updateSkillName = "naoki_update_skill"

type updateSkillTool struct {
	toolBinding
}

func (t *updateSkillTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        updateSkillName,
		Description: "Update an organization skill. Only provided fields change.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"skill_id":    {Type: definition.SchemaString, Description: "Skill UUID."},
				"name":        {Type: definition.SchemaString, Description: "New name."},
				"description": {Type: definition.SchemaString, Description: "New description."},
				"content":     {Type: definition.SchemaString, Description: "New skill instructions or playbook content."},
			},
			Required:             []string{"skill_id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *updateSkillTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			SkillID     string  `json:"skill_id"`
			Name        *string `json:"name"`
			Description *string `json:"description"`
			Content     *string `json:"content"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.SkillID == "" {
			return toolFeedback("%s: missing required `skill_id` argument", updateSkillName)
		}
		resp, err := t.svc.deps.UpdateSkill.Execute(ctx, updateskill.Command{
			SkillID:     a.SkillID,
			Name:        a.Name,
			Description: a.Description,
			Content:     a.Content,
		})
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Updated skill %s (%q).", resp.Skill.ID, resp.Skill.Name), nil
	})
}

func (t *updateSkillTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		SkillID string `json:"skill_id"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return updateSkillName
	}
	if id := truncateHuman(a.SkillID); id != "" {
		return id
	}
	return updateSkillName
}
