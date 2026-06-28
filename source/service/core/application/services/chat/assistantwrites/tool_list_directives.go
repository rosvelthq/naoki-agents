package assistantwrites

import (
	"context"
	"encoding/json"
	"strings"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	listdirectives "naokiagents/service/core/application/usecases/organizations/resources/directives/list"
	"naokiagents/service/core/ports/output"
)

const listDirectivesName = "naoki_list_directives"

type listDirectivesTool struct {
	toolBinding
}

func (t *listDirectivesTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        listDirectivesName,
		Description: "List the organization's directives with their ids and kinds. Read-only.",
		Parameters: definition.ToolSchema{
			Type:                 definition.SchemaObject,
			Properties:           map[string]*definition.ToolSchema{},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *listDirectivesTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, _ json.RawMessage) (string, error) {
		resp, err := t.svc.deps.ListDirectives.Execute(ctx, listdirectives.Command{OrganizationID: t.orgID})
		if err != nil {
			return "", err
		}
		if len(resp.Directives) == 0 {
			return "No directives found.", nil
		}
		var b strings.Builder
		for _, d := range resp.Directives {
			b.WriteString(d.ID)
			b.WriteString("  ")
			b.WriteString(d.Name)
			b.WriteString("  [")
			b.WriteString(string(d.Kind))
			b.WriteString("]\n")
		}
		return strings.TrimRight(b.String(), "\n"), nil
	})
}

func (t *listDirectivesTool) ToHumanString(_ output.LLMToolCall) string { return listDirectivesName }
