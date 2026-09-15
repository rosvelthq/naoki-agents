package process

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/gitensure"
)

// Response reports sync outcome. Closed is true when teardown succeeded.
type Response struct {
	interfaces.UseCaseBaseResponse
	Code          gitensure.Code
	ConflictPaths []string
	EnvironmentID string
	HeadSHA       string
	Message       string
	Closed        bool
}
