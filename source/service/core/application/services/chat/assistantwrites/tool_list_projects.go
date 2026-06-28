package assistantwrites

import (
	"context"
	"encoding/json"
	"strings"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	listprojects "naokiagents/service/core/application/usecases/projects/resources/projects/list"
	"naokiagents/service/core/ports/output"
)

const (
	listProjectsName     = "naoki_list_projects"
	projectsDefaultLimit = 20
	projectsMaxLimit     = 50
)

type listProjectsTool struct {
	toolBinding
}

func (t *listProjectsTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        listProjectsName,
		Description: "List projects in the organization with their ids. Read-only.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"limit": {
					Type:    definition.SchemaInteger,
					Minimum: definition.Ptr(1.0),
					Maximum: definition.Ptr(float64(projectsMaxLimit)),
					Default: float64(projectsDefaultLimit),
				},
			},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *listProjectsTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			Limit int `json:"limit"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		limit := a.Limit
		if limit <= 0 {
			limit = projectsDefaultLimit
		}
		if limit > projectsMaxLimit {
			limit = projectsMaxLimit
		}
		resp, err := t.svc.deps.ListProjects.Execute(ctx, listprojects.Command{
			OrganizationID: t.orgID,
			Offset:         0,
			Limit:          limit,
		})
		if err != nil {
			return "", err
		}
		if len(resp.Items) == 0 {
			return "No projects found.", nil
		}
		var b strings.Builder
		for _, p := range resp.Items {
			b.WriteString(p.ID)
			b.WriteString("  ")
			b.WriteString(p.Name)
			b.WriteByte('\n')
		}
		return strings.TrimRight(b.String(), "\n"), nil
	})
}

func (t *listProjectsTool) ToHumanString(_ output.LLMToolCall) string { return listProjectsName }
