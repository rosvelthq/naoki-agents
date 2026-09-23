package updateplan

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/library/tools/internal/core"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/ports/output"
)

var _ agentlooptools.Tool = (*Tool)(nil)

type planStep struct {
	Step   string `json:"step"`
	Status string `json:"status"`
}

type planArgs struct {
	Explanation string     `json:"explanation"`
	Plan        []planStep `json:"plan"`
}

func (*Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteVirtual(ctx, call, Run)
}

// Run validates the submitted plan and echoes the rendered checklist back.
// It never aborts the loop: the plan is conversational state the agent reads
// on the next turn to keep executing one step at a time.
func Run(_ context.Context, _ unit.Executor, raw json.RawMessage) (core.Result, error) {
	var a planArgs
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	if len(a.Plan) == 0 {
		return core.Feedback("update_plan: `plan` must contain at least one step")
	}

	inProgress := 0
	for i, s := range a.Plan {
		if strings.TrimSpace(s.Step) == "" {
			return core.Feedback("update_plan: step %d has an empty `step`", i+1)
		}
		switch s.Status {
		case StatusPending, StatusCompleted:
		case StatusInProgress:
			inProgress++
		default:
			return core.Feedback("update_plan: step %d has invalid status %q; use pending, in_progress, or completed", i+1, s.Status)
		}
	}
	if inProgress > 1 {
		return core.Feedback("update_plan: keep exactly one step in_progress at a time (found %d)", inProgress)
	}

	return core.Result{Content: render(a)}, nil
}

func render(a planArgs) string {
	var b strings.Builder
	done := 0
	for _, s := range a.Plan {
		if s.Status == StatusCompleted {
			done++
		}
	}
	fmt.Fprintf(&b, "Plan recorded — %d/%d steps complete.\n", done, len(a.Plan))
	if expl := strings.TrimSpace(a.Explanation); expl != "" {
		fmt.Fprintf(&b, "%s\n", expl)
	}
	b.WriteByte('\n')
	for _, s := range a.Plan {
		fmt.Fprintf(&b, "%s %s\n", marker(s.Status), strings.TrimSpace(s.Step))
	}
	b.WriteString("\nContinue with the in_progress step. Re-call update_plan after each step to mark it completed.")
	return b.String()
}

func marker(status string) string {
	switch status {
	case StatusCompleted:
		return "[x]"
	case StatusInProgress:
		return "[~]"
	default:
		return "[ ]"
	}
}
