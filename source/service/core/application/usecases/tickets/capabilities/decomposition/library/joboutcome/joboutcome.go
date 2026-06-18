package joboutcome

import (
	"fmt"

	"naokiagents/service/core/domain/job"
)

// DepthExceededNote is written to audit rows when apply refuses a nested split.
const DepthExceededNote = "decomposition_depth_exceeded"

// ExecuteAsUnitNote is written when the LLM chose not to split.
const ExecuteAsUnitNote = "decomposition_execute_as_unit"

// FallbackExecutionNote is written to orc_job_logs when apply routes to EXECUTION.
const FallbackExecutionNote = "decomposition_fallback_execution"

// FromApply maps decomposition apply outcome to a job log status.
func FromApply(applyErr error, fallbackExecution bool) (job.LogStatus, string) {
	if applyErr != nil {
		return job.LogStatusFailed, fmt.Sprintf("apply: %v", applyErr)
	}
	if fallbackExecution {
		return job.LogStatusSucceeded, FallbackExecutionNote
	}
	return job.LogStatusSucceeded, ""
}
