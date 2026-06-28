package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	updateproject "naokiagents/service/core/application/usecases/projects/resources/projects/update"
	"naokiagents/service/core/ports/output"
)

const updateProjectName = "naoki_update_project"

type updateProjectTool struct {
	toolBinding
}

func (t *updateProjectTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        updateProjectName,
		Description: "Rename a project.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"project_id": {Type: definition.SchemaString, Description: "Project UUID."},
				"name":       {Type: definition.SchemaString, Description: "New project name."},
			},
			Required:             []string{"project_id", "name"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *updateProjectTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			ProjectID string `json:"project_id"`
			Name      string `json:"name"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.ProjectID == "" || a.Name == "" {
			return toolFeedback("%s: `project_id` and `name` are required", updateProjectName)
		}
		resp, err := t.svc.deps.UpdateProject.Execute(ctx, updateproject.Command{
			OrganizationID: t.orgID,
			ProjectID:      a.ProjectID,
			Name:           a.Name,
		})
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Updated project %s (%q).", resp.ID, resp.Name), nil
	})
}

func (t *updateProjectTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		ProjectID string `json:"project_id"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return updateProjectName
	}
	if id := truncateHuman(a.ProjectID); id != "" {
		return id
	}
	return updateProjectName
}
