package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	createlink "naokiagents/service/core/application/usecases/vcs/resources/links/create"
	"naokiagents/service/core/ports/output"
)

const linkRepoToProjectName = "naoki_link_repo_to_project"

type linkRepoToProjectTool struct {
	toolBinding
}

func (t *linkRepoToProjectTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        linkRepoToProjectName,
		Description: "Link an existing GitHub repository to a project. Multiple repos can be linked to the same project. The repository must be visible to the user via their GitHub OAuth connection. Use naoki_list_github_installations and naoki_list_github_repositories to discover the installation_id and repo_id if not already known.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"project_id":       {Type: definition.SchemaString, Description: "ID of the project to link the repo to."},
				"installation_id":  {Type: definition.SchemaString, Description: "External GitHub installation ID (from naoki_list_github_installations)."},
				"repo_id":          {Type: definition.SchemaInteger, Description: "GitHub repository numeric ID (from naoki_list_github_repositories)."},
			},
			Required:             []string{"project_id", "installation_id", "repo_id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *linkRepoToProjectTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			ProjectID      string `json:"project_id"`
			InstallationID string `json:"installation_id"`
			RepoID         int64  `json:"repo_id"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.ProjectID == "" || a.InstallationID == "" || a.RepoID == 0 {
			return toolFeedback("%s: `project_id`, `installation_id`, and `repo_id` are required", linkRepoToProjectName)
		}
		if t.svc.deps.LinkGitHubRepo == nil {
			return toolFeedback("GitHub repo linking is not configured on this deployment.")
		}
		resp, err := t.svc.deps.LinkGitHubRepo.Execute(ctx, createlink.Command{
			UserID:                 t.accountID,
			ProjectID:              a.ProjectID,
			ExternalInstallationID: a.InstallationID,
			RepoID:                 a.RepoID,
		})
		if err != nil {
			return "", err
		}
		return fmt.Sprintf(
			"Linked repository %s (repo_id: %d) to project %s. Link ID: %s.",
			resp.RepoFullName, resp.RepoID, resp.ProjectID, resp.LinkID,
		), nil
	})
}

func (t *linkRepoToProjectTool) ToHumanString(_ output.LLMToolCall) string {
	return linkRepoToProjectName
}
