// Package joboutcome maps evaluation apply/publish errors onto orc_job_logs status.
package joboutcome

import (
	"fmt"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

// FromApply maps apply phase errors onto a job log status.
func FromApply(applyErr error) (job.LogStatus, string) {
	if applyErr != nil {
		return job.LogStatusFailed, fmt.Sprintf("apply: %v", applyErr)
	}
	return job.LogStatusSucceeded, ""
}

// FromApplyPublish maps apply/publish phase errors onto a job log status.
func FromApplyPublish(applyErr, pubErr error) (job.LogStatus, string) {
	if applyErr != nil {
		return job.LogStatusFailed, fmt.Sprintf("apply: %v", applyErr)
	}
	if pubErr != nil {
		if output.IsProviderError(pubErr) {
			return job.LogStatusUnworkable, fmt.Sprintf("publish: provider: %v", pubErr)
		}
		return job.LogStatusFailed, fmt.Sprintf("publish: %v", pubErr)
	}
	return job.LogStatusSucceeded, ""
}
