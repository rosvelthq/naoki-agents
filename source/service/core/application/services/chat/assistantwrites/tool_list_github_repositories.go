package assistantwrites

import (
	"context"
	"encoding/json"
	"errors"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	listinstrepos "naokiagents/service/core/application/usecases/vcs/resources/repositories/listforinstallation"
	"naokiagents/service/core/ports/output"
)

const listGitHubRepositoriesName = "naoki_list_github_repositories"

// listGitHubRepositoriesTool lists the repositories the user can connect under a
// GitHub installation and ends the turn so the workbench can render a repo
// picker. The user's choice arrives as the next message; the repo ids in this
// tool result let you call naoki_create_project_from_repository with the chosen
// repo.
type listGitHubRepositoriesTool struct {
	toolBinding
}

func (t *listGitHubRepositoriesTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        listGitHubRepositoriesName,
		Description: "Show the user the repositories they can connect under a GitHub installation. The UI renders a selectable list; the user's pick comes back as the next message. Get installation_id from naoki_list_github_installations. After the user picks, call naoki_create_project_from_repository with that repo's repo_id and the same installation_id. Take no other action in this turn.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"installation_id": {Type: definition.SchemaString, Description: "External GitHub installation id from naoki_list_github_installations."},
			},
			Required:             []string{"installation_id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *listGitHubRepositoriesTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	var a struct {
		InstallationID string `json:"installation_id"`
	}
	if err := decodeArgs(call.Arguments, &a); err != nil {
		return agentloopsvc.ToolOutput{Content: err.Error()}, nil
	}
	if a.InstallationID == "" {
		return agentloopsvc.ToolOutput{Content: listGitHubRepositoriesName + ": missing required `installation_id`. Call naoki_list_github_installations first."}, nil
	}
	if t.svc.deps.ListGitHubRepos == nil {
		return agentloopsvc.ToolOutput{Content: listGitHubRepositoriesName + ": GitHub connection is not configured on this deployment."}, nil
	}
	resp, err := t.svc.deps.ListGitHubRepos.Execute(ctx, listinstrepos.Command{
		UserID:                 t.accountID,
		ExternalInstallationID: a.InstallationID,
	})
	if err != nil {
		if errors.Is(err, listinstrepos.ErrNoIdentity) {
			return agentloopsvc.ToolOutput{Content: "The user has not connected their GitHub account yet. Call naoki_connect_github so they can authorize, then try again."}, nil
		}
		return agentloopsvc.ToolOutput{}, err
	}

	type repoEntry struct {
		FullName string `json:"full_name"`
		RepoID   int64  `json:"repo_id"`
		Private  bool   `json:"private"`
	}
	repos := make([]repoEntry, 0, len(resp.Repositories))
	for _, r := range resp.Repositories {
		repos = append(repos, repoEntry{FullName: r.FullName, RepoID: r.RepoID, Private: r.Private})
	}
	payload, err := json.Marshal(map[string]any{
		"card":            "github_repos",
		"installation_id": a.InstallationID,
		"repos":           repos,
	})
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	// End the turn so the user can pick a repository from the rendered list.
	return agentloopsvc.ToolOutput{
		Content:    string(payload),
		Abort:      true,
		StopReason: agentloopsvc.StopDone,
	}, nil
}

func (t *listGitHubRepositoriesTool) ToHumanString(_ output.LLMToolCall) string {
	return "List GitHub repositories"
}
