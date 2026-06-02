package config

import (
	"strings"

	"naokiagents/service/core/domain/job"
)

// ModelFor returns the LLM model id for an agentic job kind.
// Resolution: job-specific env → DefaultModel → "" (adapter default for that model's provider).
func (c JobsConfig) ModelFor(k job.Kind) string {
	var specific string
	switch k {
	case job.KindEvaluation:
		specific = c.Eval.Model
	case job.KindDecomposition:
		specific = c.Decomposition.Model
	case job.KindExecution:
		specific = c.Execution.Model
	case job.KindCodeReview:
		specific = c.CodeReview.Model
	case job.KindNaokifileEvaluation:
		specific = c.NaokifileEval.Model
	default:
		return strings.TrimSpace(c.DefaultModel)
	}
	if s := strings.TrimSpace(specific); s != "" {
		return s
	}
	return strings.TrimSpace(c.DefaultModel)
}
