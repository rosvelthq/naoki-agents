package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	createproject "naokiagents/service/core/application/usecases/projects/resources/projects/create"
	createlink "naokiagents/service/core/application/usecases/vcs/resources/links/create"
	"naokiagents/service/core/ports/output"
)

const createProjectFromRepositoryName = "naoki_create_project_from_repository"

// createProjectFromRepositoryTool creates a project and connects an existing
// GitHub repository to it. Use it after the user picks a repo from
// naoki_list_github_repositories. The repo is re-validated against GitHub with
// the user's token, so it cannot be forged.
type createProjectFromRepositoryTool struct {
	toolBinding
}

func (t *createProjectFromRepositoryTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        createProjectFromRepositoryName,
		Description: "Create a project and connect an existing GitHub repository to it. Use after the user picks a repo from naoki_list_github_repositories: pass that repo's repo_id and the same installation_id. After it succeeds, ask the user for a first ticket with naoki_ask_user.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"name":            {Type: definition.SchemaString, Description: "Project name."},
				"installation_id": {Type: definition.SchemaString, Description: "External GitHub installation id."},
				"repo_id":         {Type: definition.SchemaInteger, Description: "Numeric repo_id of the chosen repository from naoki_list_github_repositories."},
			},
			Required:             []string{"name", "installation_id", "repo_id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *createProjectFromRepositoryTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			Name           string `json:"name"`
			InstallationID string `json:"installation_id"`
			RepoID         int64  `json:"repo_id"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.Name == "" || a.InstallationID == "" || a.RepoID == 0 {
			return toolFeedback("%s: `name`, `installation_id` and `repo_id` are required", createProjectFromRepositoryName)
		}
		if t.svc.deps.LinkGitHubRepo == nil {
			return fmt.Sprintf("%s: GitHub connection is not configured on this deployment. Use naoki_create_project to create an empty project instead.", createProjectFromRepositoryName), nil
		}

		proj, err := t.svc.deps.CreateProject.Execute(ctx, createproject.Command{
			OrganizationID: t.orgID,
			Name:           a.Name,
		})
		if err != nil {
			return "", err
		}

		link, err := t.svc.deps.LinkGitHubRepo.Execute(ctx, createlink.Command{
			UserID:                 t.accountID,
			OrganizationID:         t.orgID,
			ProjectID:              proj.ID,
			ExternalInstallationID: a.InstallationID,
			RepoID:                 a.RepoID,
		})
		if err != nil {
			// The project exists but the repo could not be connected; surface the
			// reason so the assistant can explain instead of pretending success.
			return fmt.Sprintf("Created project %s (%q) but could not connect the repository: %v", proj.ID, proj.Name, err), nil
		}

		payload, err := json.Marshal(map[string]any{
			"card":           "project_preview",
			"project_id":     proj.ID,
			"name":           proj.Name,
			"tracker":        proj.TrackerAlias,
			"repo_full_name": link.RepoFullName,
		})
		if err != nil {
			return "", err
		}
		return string(payload), nil
	})
}

func (t *createProjectFromRepositoryTool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Name string `json:"name"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return createProjectFromRepositoryName
	}
	if name := truncateHuman(a.Name); name != "" {
		return name
	}
	return createProjectFromRepositoryName
}
