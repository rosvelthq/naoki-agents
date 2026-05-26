// Package broadcast publishes domain transition envelopes to realtime channels.
package broadcast

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type service struct {
	pub output.BroadcastPublisher
}

var _ interfaces.BroadcastService = (*service)(nil)

func New(pub output.BroadcastPublisher) interfaces.BroadcastService {
	return &service{pub: pub}
}
