package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	createproject "naokiagents/service/core/application/usecases/projects/resources/projects/create"
	"naokiagents/service/core/ports/output"
)

const createProjectName = "naoki_create_project"

type createProjectTool struct {
	toolBinding
}

func (t *createProjectTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        createProjectName,
		Description: "Create an EMPTY project in the organization (no template, agent, skills, or ticket). A default ticket tracker is created automatically. Use this only when the user explicitly wants an empty project — ask just for the name. To create a full product (template repo + expert agent + skills + build ticket), use naoki_create_project_from_plan instead.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"name": {Type: definition.SchemaString, Description: "Project name."},
			},
			Required:             []string{"name"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *createProjectTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			Name string `json:"name"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.Name == "" {
			return toolFeedback("%s: missing required `name` argument", createProjectName)
		}
		resp, err := t.svc.deps.CreateProject.Execute(ctx, createproject.Command{
			Name: a.Name,
		})
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Created project %s (%q) with tracker %q.", resp.ID, resp.Name, resp.TrackerAlias), nil
	})
}

func (t *createProjectTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Name string `json:"name"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return createProjectName
	}
	if name := truncateHuman(a.Name); name != "" {
		return name
	}
	return createProjectName
}
