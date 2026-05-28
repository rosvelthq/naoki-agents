package setnaokifile

import (
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/application/usecases/workspace/finalize_repo_eval"
)

// Status is the tool outcome class returned to the agent loop.
type Status string

const (
	StatusSuccess          Status = "success"
	StatusRetryableFailure Status = "retryable_failure"
	StatusTerminalFailure  Status = "terminal_failure"
)

// Phase names the pipeline stage that failed.
type Phase string

const (
	PhaseParse    Phase = "parse"
	PhaseValidate Phase = "validate"
	PhaseBuild    Phase = "build"
	PhaseVerify   Phase = "verify"
	PhaseSmoke    Phase = "smoke"
	PhasePublish  Phase = "publish"
	PhaseConfig   Phase = "config"
)

// Outcome is the structured tool response embedded in ToolOutput.Content.
type Outcome struct {
	Status   Status `json:"status"`
	Phase    Phase  `json:"phase,omitempty"`
	Message  string `json:"message,omitempty"`
	Note     string `json:"note,omitempty"`
	Workflow string `json:"workflow,omitempty"`
	LogTail  string `json:"log_tail,omitempty"`
}

func (o Outcome) String() string {
	switch o.Status {
	case StatusSuccess:
		if o.Note != "" {
			return fmt.Sprintf("SUCCESS: %s", o.Note)
		}
		return "SUCCESS: NAOKIFILE validated, image built, smoke passed, and published."
	default:
		var b strings.Builder
		fmt.Fprintf(&b, "%s (%s)", o.Status, o.Phase)
		if o.Workflow != "" {
			fmt.Fprintf(&b, " workflow=%s", o.Workflow)
		}
		if o.Message != "" {
			b.WriteString("\n")
			b.WriteString(o.Message)
		}
		if o.LogTail != "" {
			b.WriteString("\n--- log tail ---\n")
			b.WriteString(truncateMsg(o.LogTail, 4000))
		}
		return b.String()
	}
}

func classifyCommitError(err error) Outcome {
	if err == nil {
		return Outcome{Status: StatusSuccess}
	}
	if errors.Is(err, finalize_repo_eval.ErrAwaitingConfiguration) {
		return Outcome{
			Status:  StatusTerminalFailure,
			Phase:   PhaseConfig,
			Message: err.Error(),
		}
	}
	msg := err.Error()
	var sf *finalize_repo_eval.ErrSmokeToolFailure
	if errors.As(err, &sf) {
		return Outcome{
			Status:   StatusRetryableFailure,
			Phase:    PhaseSmoke,
			Message:  msg,
			Workflow: sf.Workflow,
			LogTail:  sf.LogTail,
		}
	}
	phase := PhaseBuild
	switch {
	case strings.Contains(msg, "parse error:") || strings.Contains(msg, "parse naokifile:"):
		phase = PhaseParse
	case strings.Contains(msg, "marshal error:"):
		phase = PhaseValidate
	case strings.Contains(msg, "naokifile: verify:"):
		phase = PhaseVerify
	case strings.Contains(msg, "build image:") || strings.Contains(msg, "naokifile:"):
		phase = PhaseBuild
	case strings.Contains(msg, "smoke"):
		phase = PhaseSmoke
	case strings.Contains(msg, "publish"):
		phase = PhasePublish
	}
	return Outcome{
		Status:  StatusRetryableFailure,
		Phase:   phase,
		Message: truncateMsg(msg, 2000),
	}
}

func truncateMsg(msg string, max int) string {
	if max <= 0 || len(msg) <= max {
		return msg
	}
	return msg[len(msg)-max:]
}
