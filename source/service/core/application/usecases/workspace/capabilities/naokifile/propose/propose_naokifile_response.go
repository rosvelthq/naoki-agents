package propose

import (
	"naokiagents/service/core/application/interfaces"
)

// Response is the drafter's output.
//
// Draft is the raw YAML to upsert into virtual_naokifiles. Summary is a
// short free-text rationale the worker can persist alongside the build
// row for operator visibility.
type Response struct {
	interfaces.UseCaseBaseResponse

	Draft   []byte
	Summary string
}

// FeedbackKind is the closed enum of failure classes the propose loop
// can surface back to the LLM. The prompt template renders a kind-
// specific block so the model can correct course.
//
// Resolution gaps (unbound WORKFLOWS.ENVIRONMENT.VARIABLES or sensitive
// values that fail to decrypt) are deliberately NOT in this enum — during
// evaluation the project may have no variables configured yet, so those
// declarations are detected and surfaced to the user via UI rather than
// being treated as LLM errors. See plan step 19 §A.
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
