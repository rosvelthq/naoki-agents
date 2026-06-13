package evaluation

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	JobID   string
	Attempt int
	Payload []byte
}
