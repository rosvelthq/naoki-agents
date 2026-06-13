package list

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID string
	ThreadID  string
	Offset    int
	Limit     int
}
