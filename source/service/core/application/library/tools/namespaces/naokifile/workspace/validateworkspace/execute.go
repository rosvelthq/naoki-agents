package validateworkspace

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/tools/internal/core"
	wsinternal "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace/internal"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	args := call.Arguments
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	var a struct {
		Workspace string `json:"workspace"`
	}
	_ = json.Unmarshal(args, &a)
	if strings.TrimSpace(a.Workspace) == "" {
		return core.ToToolOutput(core.Result{Content: wsinternal.EncodeResult(wsinternal.Blocked("workspace is required"))}), nil
	}
	return core.ExecuteWorkspace(ctx, t.host, Name, call, func(ctx context.Context, env unit.Executor, _ json.RawMessage) (core.Result, error) {
		return Run(ctx, t.deps, a.Workspace, env)
	})
}

func Run(ctx context.Context, deps wsinternal.Deps, workspace string, env unit.Executor) (core.Result, error) {
	content, err := wsinternal.ReadNaokifileBytes(ctx, env)
	if err != nil {
		return core.Result{Content: wsinternal.EncodeResult(wsinternal.Invalid(err.Error()))}, nil
	}
	parsed, err := deps.Parser.Parse(ctx, content)
	if err != nil {
		return core.Result{Content: wsinternal.EncodeResult(wsinternal.Invalid(fmt.Sprintf("parse failed: %v", err)))}, nil
	}
	if err := naokifile.Validate(parsed.Naokifile); err != nil {
		return core.Result{Content: wsinternal.EncodeResult(wsinternal.Invalid(err.Error()))}, nil
	}
	normalized := parsed.NormalizedBytes
	if len(normalized) == 0 {
		normalized = content
	}
	// Whether CHECK is configured is decided here, from the very bytes that were
	// validated, so the gate cannot later disagree with what the agent was told.
	hasCheck := len(parsed.Naokifile.Workflows.Scripts[naokifile.CheckScriptName]) > 0
	deps.Ledger.RecordValidated(workspace, wsinternal.DocumentHash(normalized), hasCheck)
	return core.Result{Content: wsinternal.EncodeResult(wsinternal.SuccessHash(normalized, parsed.Naokifile))}, nil
}
