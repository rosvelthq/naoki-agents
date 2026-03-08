package dto

import "naokiagents/core/domain/job"

type ExecutionResult struct {
	JobID           string
	Status          job.Status
	BranchName      string
	PRUrl           string
	TokensUsed      int64
	PhasesCompleted []job.Phase
	Errors          []string
}
