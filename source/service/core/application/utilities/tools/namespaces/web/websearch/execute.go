package websearch

import (
	"context"
	"encoding/json"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/utilities/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	args := call.Arguments
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	res, err := Run(ctx, t.provider, args)
	if err != nil {
		return agentloopsvc.ToolOutput{}, err
	}
	return core.ToToolOutput(res), nil
}

func Run(ctx context.Context, provider output.WebSearchProvider, raw json.RawMessage) (core.Result, error) {
	if provider == nil {
		return core.Feedback("%s: web search is not configured", Name)
	}
	var a struct {
		Query string `json:"query"`
		Count int    `json:"count"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	if a.Query == "" {
		return core.Feedback("%s: missing required `query` argument", Name)
	}
	if a.Count <= 0 {
		a.Count = defaultCount
	}
	if a.Count > maxCount {
		a.Count = maxCount
	}
	results, err := provider.Search(ctx, output.WebSearchInput{Query: a.Query, Count: a.Count})
	if err != nil {
		return core.Result{}, err
	}
	b, err := json.Marshal(results)
	if err != nil {
		return core.Result{}, err
	}
	return core.Result{Content: string(b)}, nil
}
