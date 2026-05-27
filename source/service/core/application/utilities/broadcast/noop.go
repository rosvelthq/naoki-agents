package broadcast

import (
	"context"

	"naokiagents/service/core/application/interfaces"
)

type noopBroadcast struct{}

func (noopBroadcast) Publish(context.Context, ...interfaces.BroadcastEnvelope) error {
	return nil
}

// NoopBroadcast implements [interfaces.BroadcastService] as a no-op.
var NoopBroadcast interfaces.BroadcastService = noopBroadcast{}
