package evaluate

import "naokiagents/service/core/application/interfaces"

// Status values of [Response].
const (
	// StatusQueued: a new NAOKIFILE evaluation was enqueued.
	StatusQueued = "QUEUED"
	// StatusAlreadyRunning: an evaluation for the repository was already
	// queued or running, so none was added.
	StatusAlreadyRunning = "ALREADY_RUNNING"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Status string
}
