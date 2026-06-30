package assistantwrites

import (
	"context"
	"encoding/json"

	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/services/currentorganization"
	startoauth "naokiagents/service/core/application/usecases/vcs/capabilities/oauth/start"
	"naokiagents/service/core/ports/output"
)

const connectGitHubName = "naoki_connect_github"

// connectGitHubTool starts the GitHub user-OAuth flow and surfaces the authorize
// URL to the user. Like naoki_ask_user it ends the turn: the workbench renders a
// "Connect GitHub" button from the tool result, the user authorizes in a new
// tab, and then returns to the chat. Use this only after listing tools report
// the user has no linked GitHub identity.
type connectGitHubTool struct {
	toolBinding
}

func (t *connectGitHubTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name:        connectGitHubName,
		Description: "Start connecting the user's GitHub account. The UI shows a \"Connect GitHub\" button; the user authorizes in a new tab and comes back. Call this when a repository-listing tool reports the user is not connected, then wait — once connected, the user's next message lets you list installations and repositories.",
		Parameters: definition.ToolSchema{
			Type:                 definition.SchemaObject,
			Properties:           map[string]*definition.ToolSchema{},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}

func (t *connectGitHubTool) Execute(ctx context.Context, _ output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	if t.svc.deps.StartGitHubOAuth == nil {
		return agentloopsvc.ToolOutput{Content: connectGitHubName + ": GitHub connection is not configured on this deployment."}, nil
	}
	resp, err := t.svc.deps.StartGitHubOAuth.Execute(ctx, startoauth.Command{
		UserID:         t.accountID,
		OrganizationID: currentorganization.IDFromContext(ctx),
	})
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	payload, err := json.Marshal(map[string]any{
		"card":  "github_connect",
		"url":   resp.RedirectURL,
		"label": "Connect GitHub",
	})
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	// End the turn cleanly so the user can authorize; the workbench renders the
	// connect button from this tool result.
	return agentloopsvc.ToolOutput{
		Content:    string(payload),
		Abort:      true,
		StopReason: agentloopsvc.StopDone,
	}, nil
}

func (t *connectGitHubTool) ToHumanString(_ output.LLMToolCall) string {
	return "Connect GitHub"
}
