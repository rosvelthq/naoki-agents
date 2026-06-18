package interfaces

import "context"

// WorkerActivityService batches job liveness touches for running workers.
type WorkerActivityService interface {
	Touch(ctx context.Context, jobID string)
}
