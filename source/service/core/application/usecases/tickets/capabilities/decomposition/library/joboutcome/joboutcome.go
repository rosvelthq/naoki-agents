package joboutcome

import (
	"fmt"

	"naokiagents/service/core/domain/job"
)

// DepthExceededNote is written to orc_job_logs when apply refuses past max depth.
const DepthExceededNote = "decomposition_depth_exceeded"

// FromApply maps decomposition apply outcome to a job log status.
func FromApply(applyErr error, depthExceeded bool) (job.LogStatus, string) {
	if applyErr != nil {
		return job.LogStatusFailed, fmt.Sprintf("apply: %v", applyErr)
	}
	if depthExceeded {
		return job.LogStatusSucceeded, DepthExceededNote
	}
	return job.LogStatusSucceeded, ""
}
