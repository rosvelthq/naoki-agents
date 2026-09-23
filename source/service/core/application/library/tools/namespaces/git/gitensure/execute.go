package gitensuretool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/gitensure"
	"naokiagents/service/core/application/library/tools/internal/core"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/ports/output"
)

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteWorkspace(ctx, t.host, Name, call, Run)
}

func Run(ctx context.Context, env unit.Executor, raw json.RawMessage) (core.Result, error) {
	var a struct {
		BaseBranch string `json:"base_branch"`
		Update     bool   `json:"update"`
		PushBranch string `json:"push_branch"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	base := strings.TrimSpace(a.BaseBranch)
	if base == "" {
		return core.Feedback("%s: base_branch is required", Name)
	}

	if !a.Update {
		det, err := gitensure.DetectWorkspace(ctx, env, core.WorkspacePath, base)
		if err != nil {
			if ge := gitensure.AsError(err); ge != nil {
				return core.Feedback("%s: %s", Name, ge.Error())
			}
			return core.Result{}, fmt.Errorf("%s: %w", Name, err)
		}
		if det.UpToDate {
			return core.Result{Content: fmt.Sprintf("code=%s up_to_date=true", det.Code)}, nil
		}
		return core.Feedback("%s: code=%s behind=%d cta=%s", Name, det.Code, det.Behind, det.CTA)
	}

	res, err := gitensure.Update(ctx, env, gitensure.UpdateOptions{
		WorkspaceDir: core.WorkspacePath,
		BaseBranch:   base,
		PushBranch:   strings.TrimSpace(a.PushBranch),
		AllowInPlace: true,
	})
	if err != nil {
		if ge := gitensure.AsError(err); ge != nil {
			msg := fmt.Sprintf("%s: code=%s %s", Name, ge.Code, ge.Message)
			if ge.CTA != "" {
				msg += " cta=" + ge.CTA
			}
			if len(ge.Paths) > 0 {
				msg += " paths=" + strings.Join(ge.Paths, ",")
			}
			return core.Feedback("%s", msg)
		}
		return core.Result{}, fmt.Errorf("%s: %w", Name, err)
	}
	return core.Result{Content: fmt.Sprintf("code=%s pushed=%v head=%s %s", res.Code, res.Pushed, res.HeadSHA, res.Message)}, nil
}
