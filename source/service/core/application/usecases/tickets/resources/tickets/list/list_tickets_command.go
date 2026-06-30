package list

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	TrackerID string
	Offset    int
	Limit     int
}
