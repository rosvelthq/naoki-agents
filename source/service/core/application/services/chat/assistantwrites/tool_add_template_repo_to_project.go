package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	initializerepo "naokiagents/service/core/application/usecases/vcs/resources/repositories/initialize"
	"naokiagents/service/core/ports/output"
)

const addTemplateRepoToProjectName = "naoki_add_template_repo_to_project"

type addTemplateRepoToProjectTool struct {
	toolBinding
}

func (t *addTemplateRepoToProjectTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        addTemplateRepoToProjectName,
		Description: "Initialize a new repository from a marketplace template and link it to an existing project. Use this to add a second (or third…) template-based repo to a project that already exists — for example, adding a mobile repo to a project that already has a web repo. Get template_id from naoki_search_templates. This enqueues repository initialization asynchronously.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"project_id":  {Type: definition.SchemaString, Description: "ID of the existing project to add the repo to."},
				"template_id": {Type: definition.SchemaString, Description: "Template version id from naoki_search_templates."},
				"name":        {Type: definition.SchemaString, Description: "Repository name (e.g. 'my-app-mobile')."},
				"description": {Type: definition.SchemaString, Description: "Optional repository description."},
				"private":     {Type: definition.SchemaBoolean, Description: "Create as private. Default true.", Default: true},
			},
			Required:             []string{"project_id", "template_id", "name"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *addTemplateRepoToProjectTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			ProjectID   string `json:"project_id"`
			TemplateID  string `json:"template_id"`
			Name        string `json:"name"`
			Description string `json:"description"`
			Private     *bool  `json:"private"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.ProjectID == "" || a.TemplateID == "" || a.Name == "" {
			return toolFeedback("%s: `project_id`, `template_id`, and `name` are required", addTemplateRepoToProjectName)
		}
		if t.svc.deps.InitializeRepo == nil {
			return toolFeedback("repository scaffolding is not configured on this deployment.")
		}
		private := true
		if a.Private != nil {
			private = *a.Private
		}
		resp, err := t.svc.deps.InitializeRepo.Execute(ctx, initializerepo.Command{
			UserID:      t.accountID,
			ProjectID:   a.ProjectID,
			TemplateID:  a.TemplateID,
			Name:        a.Name,
			Description: a.Description,
			Private:     private,
		})
		if err != nil {
			return "", err
		}
		return fmt.Sprintf(
			"Queued repository initialization (job %s) from template %s for project %s.",
			resp.JobID, a.TemplateID, a.ProjectID,
		), nil
	})
}

func (t *addTemplateRepoToProjectTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Name string `json:"name"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return addTemplateRepoToProjectName
	}
	if name := truncateHuman(a.Name); name != "" {
		return name
	}
	return addTemplateRepoToProjectName
}
