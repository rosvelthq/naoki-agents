package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	deleteskill "naokiagents/service/core/application/usecases/organizations/resources/skills/delete"
	"naokiagents/service/core/ports/output"
)

const deleteSkillName = "naoki_delete_skill"

type deleteSkillTool struct {
	toolBinding
}

func (t *deleteSkillTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        deleteSkillName,
		Description: "Delete an organization skill. Destructive and irreversible. Requires explicit user confirmation: call once to surface the confirmation, then again with confirm=true after the user agrees.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"skill_id": {Type: definition.SchemaString, Description: "Skill UUID."},
				"confirm":  {Type: definition.SchemaBoolean, Description: confirmDescription},
			},
			Required:             []string{"skill_id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *deleteSkillTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			SkillID string `json:"skill_id"`
			Confirm bool   `json:"confirm"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.SkillID == "" {
			return toolFeedback("%s: missing required `skill_id` argument", deleteSkillName)
		}
		if msg, ok := confirmGate(a.Confirm, fmt.Sprintf("deleting skill %s", a.SkillID)); !ok {
			return msg, nil
		}
		if _, err := t.svc.deps.DeleteSkill.Execute(ctx, deleteskill.Command{
			SkillID: a.SkillID,
		}); err != nil {
			return "", err
		}
		return fmt.Sprintf("Deleted skill %s.", a.SkillID), nil
	})
}

func (t *deleteSkillTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		SkillID string `json:"skill_id"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return deleteSkillName
	}
	if id := truncateHuman(a.SkillID); id != "" {
		return id
	}
	return deleteSkillName
}
