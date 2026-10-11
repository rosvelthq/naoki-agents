package testworkspace

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/library/tools/internal/core"
	wsinternal "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace/internal"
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
	scope, ok := t.deps.Scope(ctx, a.Workspace)
	if !ok {
		return core.ToToolOutput(core.Result{Content: wsinternal.EncodeResult(wsinternal.Blocked("workspace is not linked to a project repository"))}), nil
	}
	op := naokifile.Operation(strings.ToUpper(strings.TrimSpace(a.Operation)))
	if !op.IsValid() || op == naokifile.OperationAutomatic {
		return core.ToToolOutput(core.Result{Content: wsinternal.EncodeResult(wsinternal.Invalid("operation must be BUILD, SMOKE, RUN, or BUILD_SERVE"))}), nil
	}
	return core.ExecuteWorkspace(ctx, t.host, Name, call, func(ctx context.Context, env output.Environment, _ json.RawMessage) (core.Result, error) {
		return Run(ctx, t.deps, a.Workspace, scope, op, env)
	})
}

func Run(ctx context.Context, deps wsinternal.Deps, workspace string, scope interfaces.NaokifileScope, op naokifile.Operation, env output.Environment) (core.Result, error) {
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
	if deps.Pipeline == nil {
		return core.Result{Content: wsinternal.EncodeResult(wsinternal.Blocked("pipeline is not configured in this environment"))}, nil
	}
	// The pipeline requires a revision id to pin the operation to. Workspace bytes
	// are not a Lab revision, so the document hash stands in: it identifies the
	// exact content being tested, which is what the pin is for. Leaving it empty
	// made validateOperation reject every call, and the agent read the resulting
	// "invalid operation request" as its own NAOKIFILE being broken.
	req := interfaces.NaokifileOperationRequest{
		Scope:      scope,
		RevisionID: docHash,
		Content:    normalized,
		Source: interfaces.NaokifileSource{
			Kind:       naokifile.SourceKindRepoBlob,
			RevisionID: docHash,
		},
		ReadinessInput: naokifile.ReadyDerivationInput{
			HeadValid:      true,
			HasAnyDocument: true,
		},
	}
	switch op {
	case naokifile.OperationBuild:
		outcome, err := deps.Pipeline.Build(ctx, req)
		if err != nil {
			deps.Ledger.RecordBuild(workspace, docHash, false)
			return core.Result{Content: encodePipelineFailure("BUILD", docHash, outcome, err)}, nil
		}
		deps.Ledger.RecordBuild(workspace, docHash, outcome.Code == interfaces.NaokifileOperationSucceeded)
		return core.Result{Content: encodePipelineOutcome("BUILD", docHash, outcome)}, nil
	case naokifile.OperationSmoke:
		outcome, err := deps.Pipeline.Smoke(ctx, req)
		if err != nil {
			deps.Ledger.RecordSmoke(workspace, docHash, false)
			return core.Result{Content: encodePipelineFailure("SMOKE", docHash, outcome, err)}, nil
		}
		deps.Ledger.RecordSmoke(workspace, docHash, outcome.Code == interfaces.NaokifileOperationSucceeded)
		if outcome.Code == interfaces.NaokifileOperationNotImplemented {
			return core.Result{Content: wsinternal.EncodeResult(wsinternal.Result{
				Code:         "OPERATION_UNAVAILABLE",
				Phase:        "SMOKE",
				Message:      "SMOKE over workspace bytes is not implemented yet; BUILD gate is required for done",
				DocumentHash: docHash,
			})}, nil
		}
		return core.Result{Content: encodePipelineOutcome("SMOKE", docHash, outcome)}, nil
	default:
		return core.Result{Content: wsinternal.EncodeResult(wsinternal.Result{
			Code:         "OPERATION_UNAVAILABLE",
			Phase:        string(op),
			Message:      fmt.Sprintf("%s is not wired for ticket workspace tests in this slice", op),
			DocumentHash: docHash,
		})}, nil
	}
}

func encodePipelineOutcome(phase, docHash string, outcome interfaces.NaokifileOperationOutcome) string {
	code := "BUILD_FAILED"
	if outcome.Code == interfaces.NaokifileOperationSucceeded {
		code = wsinternal.CodeSuccess
	} else if outcome.Code == interfaces.NaokifileOperationNotConfigured {
		code = "AWAITING_CONFIGURATION"
	}
	return wsinternal.EncodeResult(wsinternal.Result{
		Code:         code,
		Phase:        phase,
		Message:      fmt.Sprintf("%s finished with code %s", phase, outcome.Code),
		DocumentHash: docHash,
	})
}

func encodePipelineFailure(phase, docHash string, outcome interfaces.NaokifileOperationOutcome, err error) string {
	return wsinternal.EncodeResult(wsinternal.Result{
		Code:         "BUILD_FAILED",
		Phase:        phase,
		Message:      fmt.Sprintf("%s failed: %v", phase, err),
		DocumentHash: docHash,
	})
}
