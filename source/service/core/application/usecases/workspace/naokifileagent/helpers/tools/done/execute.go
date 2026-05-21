package done

import (
	"context"
	"errors"
	"fmt"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/usecases/workspace/finalize_repo_eval"
	"naokiagents/service/core/ports/output"
)

func (t *Tool) Execute(ctx context.Context, _ output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	note, err := t.commit.CommitVolatile(ctx, t.st.RepoID(), t.st.Volatile(), t.st.Logger())
	if err == nil {
		t.st.RecordSuccess(note)
		return agentloopsvc.ToolOutput{
			Content: "Build succeeded.", Abort: true, StopReason: agentloopsvc.StopDone,
		}, nil
	}
	if errors.Is(err, finalize_repo_eval.ErrAwaitingConfiguration) {
		t.st.RecordTerminal(err)
		return agentloopsvc.ToolOutput{
			Content: err.Error(), Abort: true, StopReason: agentloopsvc.StopGaveUp,
		}, nil
	}
	t.st.IncrementDoneFailures()
	fb := failureFeedback(err)
	if t.st.DoneFailures() >= t.st.MaxDoneFailures() {
		return agentloopsvc.ToolOutput{Content: fb, Abort: true, StopReason: agentloopsvc.StopGaveUp}, nil
	}
	return agentloopsvc.ToolOutput{Content: fb}, nil
}

func failureFeedback(err error) string {
	msg := err.Error()
	if len(msg) > 1200 {
		msg = msg[len(msg)-1200:]
	}
	return fmt.Sprintf("Build failed:\n%s\n\nFix the NAOKIFILE and call done again.", msg)
}
