package joboutcome

import (
	"fmt"

	"naokiagents/service/core/domain/job"
)

// FromApplyPublish maps code review apply/publish/finalize errors to job log status.
// Publish failures are non-fatal once apply succeeded unless finalize fails.
// Merge failures move the ticket to MERGE_FAILED but the job succeeds with a note.
func FromApplyPublish(applyErr, pubErr, finErr error, mergeAttempted bool, mergeErr error) (job.LogStatus, string) {
	if applyErr != nil {
		return job.LogStatusFailed, fmt.Sprintf("apply: %v", applyErr)
	}
	if pubErr != nil {
		return job.LogStatusSucceeded, fmt.Sprintf("publish: %v", pubErr)
	}
	if finErr != nil {
		return job.LogStatusFailed, fmt.Sprintf("finalize: %v", finErr)
	}
	if mergeAttempted && mergeErr != nil {
		return job.LogStatusSucceeded, fmt.Sprintf("merge: %v", mergeErr)
	}
	return job.LogStatusSucceeded, ""
}
