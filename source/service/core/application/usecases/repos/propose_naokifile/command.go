// Package propose_naokifile drafts a NAOKIFILE for a repository that
// has none committed and no draft on file. It is the agentic half of
// the NAOKIFILE evaluation worker — the deterministic half (parse →
// build) lives in usecases/naokifile.
//
// Spec: .context/plan/IP-184/09-agentic-repo-evaluation-worker.md
//       .context/plan/IP-184/18-smoke-feedback-into-propose.md
package propose_naokifile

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

// Response is the drafter's output.
//
// Draft is the raw YAML to upsert into virtual_naokifiles. Summary is a
// short free-text rationale the worker can persist alongside the build
// row for operator visibility.
type Response struct {
	interfaces.UseCaseBaseResult

	Draft   []byte
	Summary string
}

// FeedbackKind is the closed enum of failure classes the propose loop
// can surface back to the LLM. The prompt template renders a kind-
// specific block so the model can correct course.
//
// Resolution gaps (RUNTIME.SECRETS / RUNTIME.ENVS that don't resolve)
// are deliberately NOT in this enum — during evaluation the project
// has no envs/secrets configured, so those declarations are detected
// and surfaced to the user via UI rather than being treated as LLM
// errors. See plan step 19 §A.
type FeedbackKind string

const (
	FeedbackNone                 FeedbackKind = ""
	FeedbackBuildFailed          FeedbackKind = "BUILD_FAILED"
	FeedbackVerifyFailed         FeedbackKind = "VERIFY_FAILED"
	FeedbackSmokeFailed          FeedbackKind = "SMOKE_FAILED"
	FeedbackDuplicateFingerprint FeedbackKind = "DUPLICATE_FINGERPRINT"
)

// Feedback is the structured signal handed back to the LLM between
// attempts. Zero value means "first attempt, no prior context".
type Feedback struct {
	Kind FeedbackKind

	// Message is the human-readable summary surfaced verbatim to the
	// LLM. For build/verify failures this is the build error string;
	// for smoke failures, a short reason; for duplicates, a reference
	// to the prior attempt's feedback.
	Message string

	// Workflow is set on FeedbackSmokeFailed only — it names which
	// WORKFLOWS.SCRIPTS entry broke ("SETUP" or the smoke entry).
	Workflow string

	// LogTail is set on FeedbackSmokeFailed only — last ~16 KiB of
	// script output. The prompt template trims further if needed.
	LogTail string
}
