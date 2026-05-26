package output

import (
	"context"

	"naokiagents/service/core/domain/broadcastenvelope"
)

// BroadcastPublisher sends broadcast envelopes to private Realtime channels.
type BroadcastPublisher interface {
	Publish(ctx context.Context, channel string, envelope broadcastenvelope.Envelope) error
}
