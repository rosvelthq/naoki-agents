package assistantwrites

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	listinsts "naokiagents/service/core/application/usecases/vcs/resources/installations/list"
	"naokiagents/service/core/ports/output"
)

const listGitHubInstallationsName = "naoki_list_github_installations"

// listGitHubInstallationsTool lists the GitHub accounts/orgs where the Naoki App
// is installed and the current user can see it. It returns data to the model
// (it does not end the turn): use it to discover which installation to pass to
// naoki_list_github_repositories when the user has more than one.
type listGitHubInstallationsTool struct {
	toolBinding
}

func (t *listGitHubInstallationsTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        listGitHubInstallationsName,
		Description: "List the GitHub accounts/organizations the user can connect (where the Naoki App is installed). If it reports the user is not connected, call naoki_connect_github. When there is exactly one installation, you can pass its id straight to naoki_list_github_repositories; with several, ask the user which one with naoki_ask_user.",
		Parameters: definition.ToolSchema{
			Type:                 definition.SchemaObject,
			Properties:           map[string]*definition.ToolSchema{},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *listGitHubInstallationsTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return runVirtual(ctx, call, func(ctx context.Context, _ json.RawMessage) (string, error) {
		if t.svc.deps.ListGitHubInstallations == nil {
			return fmt.Sprintf("%s: GitHub connection is not configured on this deployment.", listGitHubInstallationsName), nil
		}
		resp, err := t.svc.deps.ListGitHubInstallations.Execute(ctx, listinsts.Command{UserID: t.accountID})
		if err != nil {
			if errors.Is(err, listinsts.ErrNoIdentity) {
				return "The user has not connected their GitHub account yet. Call naoki_connect_github so they can authorize, then try again.", nil
			}
			return "", err
		}
		if len(resp.Installations) == 0 {
			return "No GitHub installations are visible for this user. They may need to install the Naoki App first — call naoki_connect_github.", nil
		}
		var b strings.Builder
		fmt.Fprintf(&b, "%d GitHub installation(s) available:\n", len(resp.Installations))
		for _, inst := range resp.Installations {
			fmt.Fprintf(&b, "- %s (%s) installation_id=%s\n", inst.AccountLogin, inst.AccountType, inst.ExternalID)
		}
		return strings.TrimRight(b.String(), "\n"), nil
	})
}

func (t *listGitHubInstallationsTool) ToHumanString(_ output.LLMToolCall) string {
	return "List GitHub installations"
}
