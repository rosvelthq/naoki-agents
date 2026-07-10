package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	createskill "naokiagents/service/core/application/usecases/organizations/resources/skills/create"
	"naokiagents/service/core/ports/output"
)

const createSkillName = "naoki_create_skill"

type createSkillTool struct {
	toolBinding
}

func (t *createSkillTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        createSkillName,
		Description: "Create an organization skill (a reusable capability/playbook that can be linked to agents).",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"name":        {Type: definition.SchemaString, Description: "Skill name."},
				"description": {Type: definition.SchemaString, Description: "Short description."},
				"content":     {Type: definition.SchemaString, Description: "Skill instructions or playbook content."},
			},
			Required:             []string{"name", "content"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *createSkillTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			Content     string `json:"content"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.Name == "" || a.Content == "" {
			return toolFeedback("%s: `name` and `content` are required", createSkillName)
		}
		resp, err := t.svc.deps.CreateSkill.Execute(ctx, createskill.Command{
			Name:        a.Name,
			Description: a.Description,
			Content:     a.Content,
		})
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Created skill %s (%q).", resp.Skill.ID, resp.Skill.Name), nil
	})
}

func (t *createSkillTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Name string `json:"name"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return createSkillName
	}
	if name := truncateHuman(a.Name); name != "" {
		return name
	}
	return createSkillName
}
