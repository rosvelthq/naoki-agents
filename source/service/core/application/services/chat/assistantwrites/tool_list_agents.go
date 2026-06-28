package assistantwrites

import (
	"context"
	"encoding/json"
	"strings"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	listagents "naokiagents/service/core/application/usecases/organizations/resources/agents/list"
	"naokiagents/service/core/ports/output"
)

const listAgentsName = "naoki_list_agents"

type listAgentsTool struct {
	toolBinding
}

func (t *listAgentsTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        listAgentsName,
		Description: "List the organization's agents with their ids and status. Read-only.",
		Parameters: definition.ToolSchema{
			Type:                 definition.SchemaObject,
			Properties:           map[string]*definition.ToolSchema{},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *listAgentsTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, _ json.RawMessage) (string, error) {
		resp, err := t.svc.deps.ListAgents.Execute(ctx, listagents.Command{OrganizationID: t.orgID})
		if err != nil {
			return "", err
		}
		if len(resp.Agents) == 0 {
			return "No agents found.", nil
		}
		var b strings.Builder
		for _, ag := range resp.Agents {
			b.WriteString(ag.ID)
			b.WriteString("  ")
			b.WriteString(ag.Name)
			b.WriteString("  [")
			b.WriteString(string(ag.Status))
			b.WriteString("]\n")
		}
		return strings.TrimRight(b.String(), "\n"), nil
	})
}

func (t *listAgentsTool) ToHumanString(_ output.LLMToolCall) string { return listAgentsName }
