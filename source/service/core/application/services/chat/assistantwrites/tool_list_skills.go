package assistantwrites

import (
	"context"
	"encoding/json"
	"strings"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	listskills "naokiagents/service/core/application/usecases/organizations/resources/skills/list"
	"naokiagents/service/core/ports/output"
)

const listSkillsName = "naoki_list_skills"

type listSkillsTool struct {
	toolBinding
}

func (t *listSkillsTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        listSkillsName,
		Description: "List the organization's skills with their ids and descriptions. Read-only.",
		Parameters: definition.ToolSchema{
			Type:                 definition.SchemaObject,
			Properties:           map[string]*definition.ToolSchema{},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *listSkillsTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, _ json.RawMessage) (string, error) {
		resp, err := t.svc.deps.ListSkills.Execute(ctx, listskills.Command{})
		if err != nil {
			return "", err
		}
		if len(resp.Skills) == 0 {
			return "No skills found.", nil
		}
		var b strings.Builder
		for _, sk := range resp.Skills {
			b.WriteString(sk.ID)
			b.WriteString("  ")
			b.WriteString(sk.Name)
			if desc := strings.TrimSpace(sk.Description); desc != "" {
				b.WriteString("  - ")
				b.WriteString(desc)
			}
			b.WriteString("\n")
		}
		return strings.TrimRight(b.String(), "\n"), nil
	})
}

func (t *listSkillsTool) ToHumanString(_ output.LLMToolCall) string { return listSkillsName }
