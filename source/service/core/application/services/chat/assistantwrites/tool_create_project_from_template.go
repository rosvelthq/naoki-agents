package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	createproject "naokiagents/service/core/application/usecases/projects/resources/projects/create"
	initializerepo "naokiagents/service/core/application/usecases/vcs/resources/repositories/initialize"
	"naokiagents/service/core/ports/output"
)

const createProjectFromTemplateName = "naoki_create_project_from_template"

type createProjectFromTemplateTool struct {
	toolBinding
}

func (t *createProjectFromTemplateTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        createProjectFromTemplateName,
		Description: "Create a project and scaffold its repository from a marketplace template. Get template_id from naoki_search_templates. Creates the project, then enqueues repository initialization from the template.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"name":        {Type: definition.SchemaString, Description: "Project name."},
				"template_id": {Type: definition.SchemaString, Description: "Template version id returned by naoki_search_templates."},
				"description": {Type: definition.SchemaString, Description: "Optional repository description."},
				"private":     {Type: definition.SchemaBoolean, Description: "Create the repository as private. Default true.", Default: true},
			},
			Required:             []string{"name", "template_id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *createProjectFromTemplateTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			Name        string `json:"name"`
			TemplateID  string `json:"template_id"`
			Description string `json:"description"`
			Private     *bool  `json:"private"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.Name == "" || a.TemplateID == "" {
			return toolFeedback("%s: `name` and `template_id` are required", createProjectFromTemplateName)
		}
		if t.svc.deps.InitializeRepo == nil {
			return fmt.Sprintf("%s: repository scaffolding is not configured on this deployment. Use naoki_create_project to create an empty project instead.", createProjectFromTemplateName), nil
		}

		proj, err := t.svc.deps.CreateProject.Execute(ctx, createproject.Command{
			OrganizationID: t.orgID,
			Name:           a.Name,
		})
		if err != nil {
			return "", err
		}

		private := true
		if a.Private != nil {
			private = *a.Private
		}
		init, err := t.svc.deps.InitializeRepo.Execute(ctx, initializerepo.Command{
			UserID:         t.accountID,
			OrganizationID: t.orgID,
			ProjectID:      proj.ID,
			TemplateID:     a.TemplateID,
			Name:           a.Name,
			Description:    a.Description,
			Private:        private,
		})
		if err != nil {
			return fmt.Sprintf("Created project %s (%q) but repository initialization failed: %v", proj.ID, proj.Name, err), nil
		}
		return fmt.Sprintf("Created project %s (%q) and queued repository initialization (job %s) from template %s.", proj.ID, proj.Name, init.JobID, a.TemplateID), nil
	})
}

func (t *createProjectFromTemplateTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Name string `json:"name"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return createProjectFromTemplateName
	}
	if name := truncateHuman(a.Name); name != "" {
		return name
	}
	return createProjectFromTemplateName
}
