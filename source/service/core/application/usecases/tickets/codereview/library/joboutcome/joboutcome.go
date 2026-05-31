package joboutcome

import (
	"fmt"

	"naokiagents/service/core/domain/job"
)

// FromApplyPublish maps code review apply/publish errors to job log status.
// Publish failures are non-fatal once apply succeeded.
func FromApplyPublish(applyErr, pubErr error) (job.LogStatus, string) {
	if applyErr != nil {
		return job.LogStatusFailed, fmt.Sprintf("apply: %v", applyErr)
	}
	if pubErr != nil {
		return job.LogStatusSucceeded, fmt.Sprintf("publish: %v", pubErr)
	}
	return job.LogStatusSucceeded, ""
}
