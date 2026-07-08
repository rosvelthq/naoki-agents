package listservers

import (
	"context"
	"encoding/json"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/tools/internal/core"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

type serverView struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	URL         string `json:"url"`
	Status      string `json:"status"`
}

func (t *Tool) Execute(ctx context.Context, _ output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	res, err := t.run(ctx)
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	return core.ToToolOutput(res), nil
}

func (t *Tool) run(ctx context.Context) (core.Result, error) {
	if t.servers == nil {
		return core.Feedback("%s: MCP is not configured", Name)
	}
	// An empty projectID means org scope (assistant chat): list the
	// org-scoped servers rather than a project's visible set.
	var (
		infos []interfaces.MCPServerInfo
		err   error
	)
	if t.projectID == "" {
		infos, err = t.servers.ListForOrg(ctx, t.orgID)
	} else {
		infos, err = t.servers.ListForProject(ctx, t.orgID, t.projectID)
	}
	if err != nil {
		return core.Result{}, err
	}
	if len(infos) == 0 {
		return core.Feedback("no MCP servers are available in this scope")
	}
	views := make([]serverView, len(infos))
	for i, s := range infos {
		views[i] = serverView{Name: s.Name, Description: s.Description, URL: s.URL, Status: string(s.Status)}
	}
	b, err := json.Marshal(views)
	if err != nil {
		return core.Result{}, err
	}
	return core.Result{Content: string(b)}, nil
}
