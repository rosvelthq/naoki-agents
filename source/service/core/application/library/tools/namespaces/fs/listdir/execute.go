package listdir

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/tools/internal/core"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/ports/output"
)

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteWorkspace(ctx, t.host, Name, call, Run)
}

type runArgs struct {
	Path          string   `json:"path"`
	Depth         *int     `json:"depth"`
	Limit         *int     `json:"limit"`
	Offset        int      `json:"offset"`
	ChildLimit    *int     `json:"child_limit"`
	Pattern       string   `json:"pattern"`
	Sort          string   `json:"sort"`
	Kinds         []string `json:"kinds"`
	Fields        []string `json:"fields"`
	OmittedFields []string `json:"omitted_fields"`
	Recursive     bool     `json:"recursive"`
}

func Run(ctx context.Context, env unit.Executor, raw json.RawMessage) (core.Result, error) {
	var a runArgs
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	if strings.TrimSpace(a.Path) == "" {
		a.Path = "."
	}
	abs, err := core.ResolveWorkspacePath(a.Path)
	if err != nil {
		return core.Feedback("%v", err)
	}
	opts, err := resolveListOpts(a.Depth, a.Limit, a.Offset, a.ChildLimit, a.Recursive, a.Pattern, a.Sort, a.Kinds, a.Fields, a.OmittedFields)
	if err != nil {
		return core.Feedback("%v", err)
	}

	if runner := core.WorkspaceToolsFrom(ctx); runner != nil {
		payload := map[string]any{
			"path":        abs,
			"depth":       opts.depth,
			"limit":       opts.limit,
			"offset":      opts.offset,
			"child_limit": opts.childLimit,
			"sort":        opts.sort,
		}
		if a.Pattern != "" {
			payload["pattern"] = a.Pattern
		}
		if len(a.Kinds) > 0 {
			payload["kinds"] = a.Kinds
		}
		if len(a.Fields) > 0 {
			payload["fields"] = a.Fields
		}
		if len(a.OmittedFields) > 0 {
			payload["omitted_fields"] = a.OmittedFields
		}
		body, _ := json.Marshal(payload)
		res, err := runner.RunTool(ctx, Name, body)
		switch {
		case err == nil && res.OK:
			return core.Result{Content: res.Content}, nil
		case err == nil && !res.OK:
			return core.Feedback("%s: %s", Name, strings.TrimSpace(res.Error))
		case errors.Is(err, unit.ErrToolUnsupported):
			// Fall through to Exec-based listing.
		case err != nil:
			return core.Result{}, fmt.Errorf("%s pod tool: %w", Name, err)
		}
	}

	stat, err := env.Exec(ctx, []string{"sh", "-c", fmt.Sprintf("test -d '%s'", shellSingleQuote(abs))}, core.WorkspacePath)
	if err != nil {
		return core.Result{}, err
	}
	if stat.ExitCode != 0 {
		return core.Feedback("%s %q: not a directory", Name, abs)
	}

	res, err := collect(ctx, env, abs, opts)
	if err != nil {
		if strings.Contains(err.Error(), "exit ") {
			return core.Feedback("%s %q: %v", Name, abs, err)
		}
		return core.Result{}, err
	}
	return core.Result{Content: encodeTOON(res.listed, res.omitted, res.truncated, res.chunk, opts.fields, opts.omitted)}, nil
}

func shellSingleQuote(s string) string {
	return strings.ReplaceAll(s, "'", `'\''`)
}
