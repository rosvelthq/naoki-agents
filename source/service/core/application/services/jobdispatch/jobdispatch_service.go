package jobdispatch

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type service struct {
	queue        output.JobQueue
	entitlements interfaces.EntitlementsService
}

var _ interfaces.JobDispatchService = (*service)(nil)

func New(queue output.JobQueue, entitlements interfaces.EntitlementsService) interfaces.JobDispatchService {
	return &service{queue: queue, entitlements: entitlements}
}
