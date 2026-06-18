package workeractivity

import (
	"context"

	"naokiagents/service/core/application/interfaces"
)

type noop struct{}

func (noop) Touch(context.Context, string) {}

var _ interfaces.WorkerActivityService = noop{}

// Noop implements [interfaces.WorkerActivityService] as a no-op.
var Noop interfaces.WorkerActivityService = noop{}
