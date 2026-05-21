package webfetch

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

func Run(ctx context.Context, provider output.WebFetchProvider, raw json.RawMessage) (core.Result, error) {
	if provider == nil {
		return core.Feedback("%s: web fetch is not configured", Name)
	}
	var a struct {
		URL      string `json:"url"`
		MaxChars int    `json:"max_chars"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	if a.URL == "" {
		return core.Feedback("%s: missing required `url` argument", Name)
	}
	if a.MaxChars <= 0 {
		a.MaxChars = defaultMaxChars
	}
	if a.MaxChars > hardMaxChars {
		a.MaxChars = hardMaxChars
	}
	result, err := provider.Fetch(ctx, output.WebFetchInput{URL: a.URL, MaxChars: a.MaxChars})
	if err != nil {
		return core.Result{}, err
	}
	b, err := json.Marshal(result)
	if err != nil {
		return core.Result{}, err
	}
	return core.Result{Content: string(b)}, nil
}
