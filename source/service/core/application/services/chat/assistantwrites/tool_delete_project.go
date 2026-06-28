package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	deleteproject "naokiagents/service/core/application/usecases/projects/resources/projects/delete"
	"naokiagents/service/core/ports/output"
)

const deleteProjectName = "naoki_delete_project"

type deleteProjectTool struct {
	toolBinding
}

func (t *deleteProjectTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        deleteProjectName,
		Description: "Delete a project and its tickets. Destructive and irreversible. Requires explicit user confirmation: call once to surface the confirmation, then again with confirm=true after the user agrees.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"project_id": {Type: definition.SchemaString, Description: "Project UUID."},
				"confirm":    {Type: definition.SchemaBoolean, Description: confirmDescription},
			},
			Required:             []string{"project_id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *deleteProjectTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			ProjectID string `json:"project_id"`
			Confirm   bool   `json:"confirm"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.ProjectID == "" {
			return toolFeedback("%s: missing required `project_id` argument", deleteProjectName)
		}
		if msg, ok := confirmGate(a.Confirm, fmt.Sprintf("deleting project %s", a.ProjectID)); !ok {
			return msg, nil
		}
		if _, err := t.svc.deps.DeleteProject.Execute(ctx, deleteproject.Command{
			OrganizationID: t.orgID,
			ProjectID:      a.ProjectID,
		}); err != nil {
			return "", err
		}
		return fmt.Sprintf("Deleted project %s.", a.ProjectID), nil
	})
}

func (t *deleteProjectTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		ProjectID string `json:"project_id"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return deleteProjectName
	}
	if id := truncateHuman(a.ProjectID); id != "" {
		return id
	}
	return deleteProjectName
}
