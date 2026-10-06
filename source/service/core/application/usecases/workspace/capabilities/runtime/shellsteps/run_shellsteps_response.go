package shellsteps

import (
	"naokiagents/service/core/application/interfaces"
)

type Response struct {
	interfaces.UseCaseBaseResponse

	ExitCode       int
	CombinedStdout string
	LastStderr     string
	FailedStep     int
	FailedCommand  string
}
