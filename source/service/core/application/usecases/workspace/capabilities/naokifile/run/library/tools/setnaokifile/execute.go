package setnaokifile

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	wshelpers "naokiagents/service/core/application/usecases/workspace/library"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

type args struct {
	NaokifileYAML string `json:"naokifile_yaml"`
}

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	var a args
	if err := json.Unmarshal(call.Arguments, &a); err != nil {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("invalid arguments: %v", err)}, nil
	}
	yamlBody := strings.TrimSpace(a.NaokifileYAML)
	if yamlBody == "" {
		return agentloopsvc.ToolOutput{Content: "naokifile_yaml is required"}, nil
	}

	parsed, err := t.parser.Parse(ctx, []byte(yamlBody))
	if err != nil {
		out := Outcome{
			Status:  StatusRetryableFailure,
			Phase:   PhaseParse,
			Message: err.Error(),
		}
		return retryOrTerminal(t.st, out), nil
	}

	nf := wshelpers.NormalizeDraft(parsed.Naokifile, t.st.RepoShortName())
	if err := naokifile.Validate(nf); err != nil {
		out := Outcome{
			Status:  StatusRetryableFailure,
			Phase:   PhaseValidate,
			Message: err.Error(),
		}
		return retryOrTerminal(t.st, out), nil
	}

	canonical, err := t.parser.Marshal(nf)
	if err != nil {
		out := Outcome{
			Status:  StatusRetryableFailure,
			Phase:   PhaseValidate,
			Message: fmt.Sprintf("marshal: %v", err),
		}
		return retryOrTerminal(t.st, out), nil
	}

	note, err := t.commit.Execute(ctx, t.st.RepoID(), canonical, t.st.Logger())
	if err != nil {
		out := classifyCommitError(err)
		if out.Status == StatusTerminalFailure {
			t.st.RecordTerminal(err)
			return agentloopsvc.ToolOutput{
				Content: out.String(), Abort: true, StopReason: agentloopsvc.StopGaveUp,
			}, nil
		}
		return retryOrTerminal(t.st, out), nil
	}

	t.st.RecordSuccess(note)
	success := Outcome{Status: StatusSuccess, Note: note}
	return agentloopsvc.ToolOutput{
		Content: success.String(), Abort: true, StopReason: agentloopsvc.StopDone,
	}, nil
}

func retryOrTerminal(st LoopState, out Outcome) agentloopsvc.ToolOutput {
	st.RecordFailure(out.failureSummary())
	st.IncrementSetFailures()
	content := out.String()
	if st.SetFailures() >= st.MaxSetFailures() {
		return agentloopsvc.ToolOutput{
			Content: content + fmt.Sprintf(
				"\n\nBudget exhausted after %d failed set_naokifile attempts (max %d).",
				st.SetFailures(), st.MaxSetFailures(),
			),
			Abort: true, StopReason: agentloopsvc.StopGaveUp,
		}
	}
	return agentloopsvc.ToolOutput{Content: content + "\n\nRevise the NAOKIFILE and call set_naokifile again."}
}
