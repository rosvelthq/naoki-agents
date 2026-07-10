package assistantwrites

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	listrepolinks "naokiagents/service/core/application/usecases/vcs/resources/links/list"
	"naokiagents/service/core/ports/output"
)

const listProjectReposName = "naoki_list_project_repos"

type listProjectReposTool struct {
	toolBinding
}

func (t *listProjectReposTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        listProjectReposName,
		Description: "List the GitHub repositories linked to a project. Returns repo names, IDs, and default branches. Read-only. Use this to show the user which repos are already connected before offering to link more.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"project_id": {Type: definition.SchemaString, Description: "ID of the project whose linked repos to list."},
			},
			Required:             []string{"project_id"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *listProjectReposTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, raw json.RawMessage) (string, error) {
		var a struct {
			ProjectID string `json:"project_id"`
		}
		if err := decodeArgs(raw, &a); err != nil {
			return toolFeedback("%v", err)
		}
		if a.ProjectID == "" {
			return toolFeedback("%s: `project_id` is required", listProjectReposName)
		}
		if t.svc.deps.ListProjectLinks == nil {
			return toolFeedback("VCS repo link listing is not configured on this deployment.")
		}
		resp, err := t.svc.deps.ListProjectLinks.Execute(ctx, listrepolinks.Command{
			ProjectID: a.ProjectID,
		})
		if err != nil {
			return "", err
		}
		if len(resp.Links) == 0 {
			return fmt.Sprintf("No repositories linked to project %s.", a.ProjectID), nil
		}
		var b strings.Builder
		for _, l := range resp.Links {
			b.WriteString(fmt.Sprintf("- %s (repo_id: %d, branch: %s, link_id: %s)\n",
				l.RepoFullName, l.RepoID, l.DefaultBranch, l.ID))
		}
		return strings.TrimRight(b.String(), "\n"), nil
	})
}

func (t *listProjectReposTool) ToHumanString(_ output.LLMToolCall) string {
	return listProjectReposName
}
