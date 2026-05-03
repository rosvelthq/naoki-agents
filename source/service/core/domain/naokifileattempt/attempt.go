// Package naokifileattempt is the domain type for the per-attempt log
// of the agentic NAOKIFILE evaluation loop. One Attempt is recorded
// per propose iteration within a job, regardless of whether the
// attempt produced a build, was deduped on fingerprint, or short-
// circuited on a smoke failure.
//
// Spec: .context/plan/IP-184/18-smoke-feedback-into-propose.md
package naokifileattempt

import "time"

// Kind mirrors propose_naokifile.FeedbackKind at the domain layer so
// the persistence port doesn't import the usecase package. Values are
// the wire-format strings persisted in feedback_kind.
type Kind string

const (
	KindBuildFailed          Kind = "BUILD_FAILED"
	KindVerifyFailed         Kind = "VERIFY_FAILED"
	KindSmokeFailed          Kind = "SMOKE_FAILED"
	KindDuplicateFingerprint Kind = "DUPLICATE_FINGERPRINT"
)

// Attempt is one row in naokifile_evaluation_attempts. FeedbackKind
// is empty on the attempt that ultimately succeeded (if any).
type Attempt struct {
	ID           string
	RepositoryID string
	JobID        string
	Attempt      int
	Fingerprint  string
	FeedbackKind Kind
	FeedbackMsg  string
	Workflow     string
	LogTail      string
	CreatedAt    time.Time
}
