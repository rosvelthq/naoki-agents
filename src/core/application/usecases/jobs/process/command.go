package process

import "naokiagents/core/domain/job"

type Command struct {
	Job *job.Job
}
