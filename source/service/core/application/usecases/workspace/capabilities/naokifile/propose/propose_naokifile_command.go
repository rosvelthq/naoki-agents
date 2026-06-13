// Package propose_naokifile drafts a NAOKIFILE for a repository that
// has none committed and no draft on file. It is the agentic half of
// the NAOKIFILE evaluation worker — the deterministic half (parse →
// build) lives in usecases/naokifile.
//
// Spec: .context/plan/IP-184/09-agentic-repo-evaluation-worker.md
//
//	.context/plan/IP-184/18-smoke-feedback-into-propose.md
package propose

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// Command runs one agentic drafting attempt.
//
// PreviousDraft is the raw YAML the previous attempt produced. Feedback
// describes what went wrong with it; the prompt template branches on
// Feedback.Kind so the LLM gets framing appropriate to the failure
// class. Both fields are zero on the first attempt.
type Command struct {
	interfaces.UseCaseBaseCommand

	RepositoryID  string
	PreviousDraft []byte
	Feedback      Feedback

	// Log is optional correlation logger; nil uses [NewUseCase] default.
	Log output.Logger

	// ProposeAttempt labels this attempt in logs (e.g. 1..MaxProposeAttempts).
	ProposeAttempt int
}
