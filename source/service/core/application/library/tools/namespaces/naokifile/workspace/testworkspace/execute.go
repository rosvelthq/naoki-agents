package testworkspace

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
		Operation string `json:"operation"`
	}
	if err := core.DecodeArgs(args, &a); err != nil {
		return core.ToToolOutput(core.Result{Content: wsinternal.EncodeResult(wsinternal.Invalid(err.Error()))}), nil
	}
	if strings.TrimSpace(a.Workspace) == "" {
		return core.ToToolOutput(core.Result{Content: wsinternal.EncodeResult(wsinternal.Blocked("workspace is required"))}), nil
	}
	op := naokifile.Operation(strings.ToUpper(strings.TrimSpace(a.Operation)))
	if !op.IsValid() {
		return core.ToToolOutput(core.Result{Content: wsinternal.EncodeResult(wsinternal.Invalid("operation must be BUILD, SMOKE, RUN, or BUILD_SERVE"))}), nil
	}
	return core.ExecuteWorkspace(ctx, t.host, Name, call, func(ctx context.Context, env unit.Executor, _ json.RawMessage) (core.Result, error) {
		return Run(ctx, t.deps, a.Workspace, op, env)
	})
}

func Run(ctx context.Context, deps wsinternal.Deps, workspace string, op naokifile.Operation, env unit.Executor) (core.Result, error) {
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
	docHash := wsinternal.DocumentHash(normalized)

	// Everything but BUILD is refused here rather than downstream. The document
	// may well declare a CHECK script, so the failure has nothing to do with what
	// the agent wrote, and saying so is what keeps it from "fixing" a working
	// file.
	if !naokifile.IsImplemented(op) {
		return core.Result{Content: wsinternal.EncodeResult(wsinternal.Result{
			Code:         wsinternal.CodeBlocked,
			Phase:        op.String(),
			Message:      fmt.Sprintf("%s cannot be executed by this platform yet; only BUILD runs for real", op),
			DocumentHash: docHash,
		})}, nil
	}

	if deps.Build == nil {
		return core.Result{Content: wsinternal.EncodeResult(wsinternal.Result{
			Code:         wsinternal.CodeBlocked,
			Phase:        op.String(),
			Message:      "no image builder is wired in this deployment",
			DocumentHash: docHash,
		})}, nil
	}

	outcome, err := deps.Build(ctx, parsed.Naokifile)
	if err != nil {
		deps.Ledger.RecordBuild(workspace, docHash, false)
		return core.Result{Content: wsinternal.EncodeResult(wsinternal.Result{
			Code:         CodeBuildFailed,
			Phase:        op.String(),
			Message:      fmt.Sprintf("BUILD failed: %v", err),
			DocumentHash: docHash,
			// A build fails on what the document declares, so retrying the same
			// bytes fails the same way: the agent has to change something first.
			Retryable: false,
		})}, nil
	}
	deps.Ledger.RecordBuild(workspace, docHash, true)
	return core.Result{Content: wsinternal.EncodeResult(wsinternal.Result{
		Code:             wsinternal.CodeSuccess,
		Phase:            op.String(),
		Message:          buildMessage(outcome),
		DocumentHash:     docHash,
		ImageFingerprint: outcome.Fingerprint,
	})}, nil
}

// CodeBuildFailed distinguishes "your document does not build" from "your
// document is malformed", which are different jobs for the agent.
const CodeBuildFailed = "BUILD_FAILED"

func buildMessage(outcome wsinternal.BuildOutcome) string {
	if outcome.Cached {
		// A cache hit is still proof: this exact document already produced an
		// image, so nothing about it is unverified.
		return "BUILD succeeded (image already built for this document)"
	}
	return "BUILD succeeded"
}
